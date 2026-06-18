package publisher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"memtgbot/internal/meme"
)

// ── caption ──────────────────────────────────────────────────────────────────

func TestCaption_Reddit(t *testing.T) {
	m := meme.Meme{
		Title:     "Funny meme",
		Subreddit: "memes",
		Permalink: "https://www.reddit.com/r/memes/comments/abc/",
	}
	got := caption(m)
	if !strings.Contains(got, "r/memes") {
		t.Errorf("caption missing subreddit: %q", got)
	}
	if !strings.Contains(got, "Funny meme") {
		t.Errorf("caption missing title: %q", got)
	}
	if !strings.Contains(got, "Original on Reddit") {
		t.Errorf("caption missing link label: %q", got)
	}
}

func TestCaption_9GAG(t *testing.T) {
	m := meme.Meme{
		Title:     "LOL",
		Subreddit: "9GAG",
		Permalink: "https://9gag.com/gag/abc",
	}
	got := caption(m)
	if !strings.Contains(got, "9GAG") {
		t.Errorf("caption missing 9GAG label: %q", got)
	}
	if !strings.Contains(got, "Original on 9GAG") {
		t.Errorf("caption missing 9GAG link label: %q", got)
	}
}

func TestCaption_EmptyTitle(t *testing.T) {
	m := meme.Meme{Subreddit: "memes", Permalink: "https://example.com"}
	got := caption(m)
	if !strings.Contains(got, "Meme") {
		t.Errorf("caption should fall back to 'Meme': %q", got)
	}
}

func TestCaption_HTMLEntitiesEscaped(t *testing.T) {
	m := meme.Meme{
		Title:     "<script>alert('xss')</script>",
		Subreddit: "memes",
		Permalink: "https://www.reddit.com/r/memes/",
	}
	got := caption(m)
	if strings.Contains(got, "<script>") {
		t.Errorf("caption did not escape HTML in title: %q", got)
	}
}

// ── userFacingError ───────────────────────────────────────────────────────────

func TestUserFacingError_Timeout(t *testing.T) {
	got := userFacingError(context.DeadlineExceeded)
	if !strings.Contains(got, "timed out") {
		t.Errorf("unexpected message: %q", got)
	}
}

func TestUserFacingError_PublicationRunning(t *testing.T) {
	err := errors.New("publication is already running")
	got := userFacingError(err)
	if !strings.Contains(got, "already running") {
		t.Errorf("unexpected message: %q", got)
	}
}

func TestUserFacingError_RedditBlocked(t *testing.T) {
	err := errors.New("fetch public reddit failed: reddit returned 403")
	got := userFacingError(err)
	if !strings.Contains(got, "Reddit blocked") {
		t.Errorf("unexpected message: %q", got)
	}
}

func TestUserFacingError_Generic(t *testing.T) {
	err := errors.New("some unknown error")
	got := userFacingError(err)
	if !strings.Contains(got, "some unknown error") {
		t.Errorf("unexpected message: %q", got)
	}
}

// ── checkTelegramResponse ─────────────────────────────────────────────────────

func TestCheckTelegramResponse_2xx(t *testing.T) {
	for _, code := range []int{200, 201, 204} {
		rec := httptest.NewRecorder()
		rec.WriteHeader(code)
		resp := rec.Result()
		if err := checkTelegramResponse(resp); err != nil {
			t.Errorf("code %d: unexpected error: %v", code, err)
		}
	}
}

func TestCheckTelegramResponse_WithDescription(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusForbidden)
	body := `{"description":"bot was blocked by the user","ok":false}`
	rec.Body.WriteString(body)
	resp := rec.Result()
	err := checkTelegramResponse(resp)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "bot was blocked") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCheckTelegramResponse_RateLimit(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusTooManyRequests)
	body := `{"description":"Too Many Requests","parameters":{"retry_after":30}}`
	rec.Body.WriteString(body)
	resp := rec.Result()
	err := checkTelegramResponse(resp)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "retry_after=30s") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCheckTelegramResponse_UnknownError(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusInternalServerError)
	resp := rec.Result()
	err := checkTelegramResponse(resp)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// ── DownloadMedia ─────────────────────────────────────────────────────────────

func TestDownloadMedia_Success(t *testing.T) {
	payload := []byte("fake image data")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(payload)
	}))
	defer srv.Close()

	data, err := DownloadMedia(context.Background(), srv.Client(), srv.URL, 1024*1024, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(payload) {
		t.Fatalf("got %q, want %q", data, payload)
	}
}

func TestDownloadMedia_Non2xxError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_, err := DownloadMedia(context.Background(), srv.Client(), srv.URL, 1024*1024, 0, "")
	if err == nil {
		t.Fatal("expected error for 404")
	}
}

func TestDownloadMedia_ContentLengthTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10000000")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data"))
	}))
	defer srv.Close()

	_, err := DownloadMedia(context.Background(), srv.Client(), srv.URL, 100, 0, "")
	if err == nil {
		t.Fatal("expected error for oversized media")
	}
	if !strings.Contains(err.Error(), "too large") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDownloadMedia_BodyTooLarge(t *testing.T) {
	bigData := make([]byte, 200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(bigData)
	}))
	defer srv.Close()

	_, err := DownloadMedia(context.Background(), srv.Client(), srv.URL, 100, 0, "")
	if err == nil {
		t.Fatal("expected error when body exceeds maxBytes")
	}
	if !strings.Contains(err.Error(), "too large") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDownloadMedia_SetsUserAgent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	DownloadMedia(context.Background(), srv.Client(), srv.URL, 1024*1024, 0, "TestBot/1.0")
	if gotUA != "TestBot/1.0" {
		t.Fatalf("User-Agent = %q, want TestBot/1.0", gotUA)
	}
}

// ── parseCommand ──────────────────────────────────────────────────────────────

func TestParseCommand(t *testing.T) {
	cases := []struct {
		text   string
		want   string
		wantOK bool
	}{
		{"/start", "/start", true},
		{"/help", "/help", true},
		{"/new", "/new", true},
		{"/START", "/start", true},
		{"/new@MyBot", "/new", true},
		{"hello", "hello", false},
		{"", "", false},
		{"/unknown", "/unknown", false},
	}
	for _, tc := range cases {
		got, ok := parseCommand(tc.text)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseCommand(%q) = (%q, %v), want (%q, %v)", tc.text, got, ok, tc.want, tc.wantOK)
		}
	}
}

// ── Telegram.Publish via httptest mock ───────────────────────────────────────

func okTelegramResponse(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, `{"ok":true}`)
}

func errorTelegramResponse(w http.ResponseWriter, code int, desc string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	body := map[string]interface{}{"ok": false, "description": desc}
	json.NewEncoder(w).Encode(body)
}

func TestPublish_Photo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "sendPhoto") {
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
		okTelegramResponse(w)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	m := meme.Meme{ID: "1", Title: "Test", Subreddit: "memes", Permalink: "https://reddit.com/r/memes/comments/1/"}
	items := []MediaItem{{Kind: meme.MediaKindPhoto, Data: []byte("fake")}}
	if err := tg.Publish(context.Background(), m, items); err != nil {
		t.Fatal(err)
	}
}

func TestPublish_Animation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "sendAnimation") {
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
		okTelegramResponse(w)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	m := meme.Meme{ID: "2", Title: "GIF", Subreddit: "gifs", Permalink: "https://reddit.com/r/gifs/comments/2/"}
	items := []MediaItem{{Kind: meme.MediaKindAnimation, Data: []byte("fake")}}
	if err := tg.Publish(context.Background(), m, items); err != nil {
		t.Fatal(err)
	}
}

func TestPublish_Video(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "sendVideo") {
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
		okTelegramResponse(w)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	m := meme.Meme{ID: "3", Title: "Vid", Subreddit: "funny", Permalink: "https://reddit.com/r/funny/comments/3/"}
	items := []MediaItem{{Kind: meme.MediaKindVideo, Data: []byte("fake")}}
	if err := tg.Publish(context.Background(), m, items); err != nil {
		t.Fatal(err)
	}
}

func TestPublish_MediaGroup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "sendMediaGroup") {
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
		okTelegramResponse(w)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	m := meme.Meme{ID: "4", Title: "Album", Subreddit: "pics", Permalink: "https://reddit.com/r/pics/comments/4/"}
	items := []MediaItem{
		{Kind: meme.MediaKindPhoto, Data: []byte("img1")},
		{Kind: meme.MediaKindPhoto, Data: []byte("img2")},
	}
	if err := tg.Publish(context.Background(), m, items); err != nil {
		t.Fatal(err)
	}
}

func TestPublish_EmptyItems(t *testing.T) {
	tg := NewTelegram(http.DefaultClient, "token", "@chan", 0)
	m := meme.Meme{ID: "5"}
	err := tg.Publish(context.Background(), m, nil)
	if err == nil {
		t.Fatal("expected error for empty items")
	}
}

func TestPublish_UnsupportedKind(t *testing.T) {
	tg := NewTelegram(http.DefaultClient, "token", "@chan", 0)
	m := meme.Meme{ID: "6"}
	err := tg.Publish(context.Background(), m, []MediaItem{{Kind: "unknown", Data: []byte("x")}})
	if err == nil {
		t.Fatal("expected error for unknown kind")
	}
}

func TestPublish_TelegramError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		errorTelegramResponse(w, http.StatusForbidden, "bot was kicked from the channel")
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	m := meme.Meme{ID: "7", Subreddit: "memes", Permalink: "https://example.com"}
	items := []MediaItem{{Kind: meme.MediaKindPhoto, Data: []byte("x")}}
	err := tg.Publish(context.Background(), m, items)
	if err == nil {
		t.Fatal("expected error for Telegram API error")
	}
	if !strings.Contains(err.Error(), "bot was kicked") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// newTestTelegram creates a Telegram client pointing at the test server.
// It replaces the API URL by using a transport that rewrites the host.
func newTestTelegram(srv *httptest.Server) *Telegram {
	// Use the test server's client, but we need to intercept the Telegram API URL.
	// The simplest approach: use a custom RoundTripper that redirects all requests
	// to the test server.
	client := &http.Client{
		Transport: &redirectTransport{target: srv.URL, base: srv.Client().Transport},
	}
	return NewTelegram(client, "testtoken", "@testchan", 0)
}

type redirectTransport struct {
	target string
	base   http.RoundTripper
}

func (rt *redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Rewrite the scheme+host to point to our test server while preserving
	// the path (which contains the Telegram method name like /sendPhoto).
	newURL := *req.URL
	newURL.Scheme = "http"
	newURL.Host = strings.TrimPrefix(rt.target, "http://")
	req2 := req.Clone(req.Context())
	req2.URL = &newURL
	return rt.base.RoundTrip(req2)
}
