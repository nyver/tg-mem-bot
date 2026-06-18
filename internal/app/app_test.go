package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"memtgbot/internal/config"
	"memtgbot/internal/meme"
	"memtgbot/internal/publisher"
)

// ── test doubles ─────────────────────────────────────────────────────────────

type mockSource struct {
	memes []meme.Meme
	err   error
}

func (m *mockSource) Top(_ context.Context, _ []string) ([]meme.Meme, error) {
	return m.memes, m.err
}

type mockPublisher struct {
	err error
	got []publisher.MediaItem
}

func (m *mockPublisher) Publish(_ context.Context, _ meme.Meme, items []publisher.MediaItem) error {
	m.got = items
	return m.err
}

type mockStore struct {
	postedIDs   map[string]bool
	markErr     error
	alreadyErr  error
}

func newMockStore() *mockStore {
	return &mockStore{postedIDs: make(map[string]bool)}
}

func (m *mockStore) AlreadyPosted(_ context.Context, id string) (bool, error) {
	if m.alreadyErr != nil {
		return false, m.alreadyErr
	}
	return m.postedIDs[id], nil
}

func (m *mockStore) MarkPosted(_ context.Context, id string) error {
	if m.markErr != nil {
		return m.markErr
	}
	m.postedIDs[id] = true
	return nil
}

func (m *mockStore) PostedToday(_ context.Context, _ *time.Location) (bool, error) { return false, nil }
func (m *mockStore) DeletePostedBefore(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}
func (m *mockStore) Close() error { return nil }

// ── helpers ───────────────────────────────────────────────────────────────────

func testCfg(mediaServerURL string) config.Config {
	return config.Config{
		MaxMediaMB:      10,
		RetryMax:        0,
		RedditUserAgent: "test/1.0",
	}
}

func photoMeme(id, url string) meme.Meme {
	return meme.Meme{
		ID:        id,
		Title:     "test meme",
		Subreddit: "memes",
		Permalink: "https://reddit.com/r/memes/comments/" + id + "/",
		MediaURL:  url,
		Kind:      meme.MediaKindPhoto,
		Score:     100,
	}
}

// ── RunOnce ───────────────────────────────────────────────────────────────────

func TestRunOnce_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("fake image data"))
	}))
	defer srv.Close()

	src := &mockSource{memes: []meme.Meme{photoMeme("abc", srv.URL+"/image.jpg")}}
	pub := &mockPublisher{}
	st := newMockStore()
	cfg := testCfg(srv.URL)
	a := New(cfg, srv.Client(), src, pub, st, slog.Default())

	published, err := a.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !published {
		t.Fatal("expected published=true")
	}
	if !st.postedIDs["abc"] {
		t.Fatal("expected meme to be marked as posted")
	}
}

func TestRunOnce_NoCandidates(t *testing.T) {
	src := &mockSource{memes: []meme.Meme{}}
	pub := &mockPublisher{}
	st := newMockStore()
	cfg := testCfg("")
	a := New(cfg, http.DefaultClient, src, pub, st, slog.Default())

	published, err := a.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if published {
		t.Fatal("expected published=false when no candidates")
	}
}

func TestRunOnce_SourceError(t *testing.T) {
	src := &mockSource{err: errors.New("source failed")}
	pub := &mockPublisher{}
	st := newMockStore()
	cfg := testCfg("")
	a := New(cfg, http.DefaultClient, src, pub, st, slog.Default())

	_, err := a.RunOnce(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestRunOnce_SkipsFailedCandidate(t *testing.T) {
	// First candidate has a broken media URL, second is served via httptest.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("img"))
	}))
	defer srv.Close()

	bad := photoMeme("bad", "http://127.0.0.1:1/unreachable.jpg")
	bad.Score = 200
	good := photoMeme("good", srv.URL+"/ok.jpg")
	good.Score = 100

	src := &mockSource{memes: []meme.Meme{bad, good}}
	pub := &mockPublisher{}
	st := newMockStore()
	cfg := testCfg(srv.URL)
	a := New(cfg, srv.Client(), src, pub, st, slog.Default())

	published, err := a.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !published {
		t.Fatal("expected published=true after skipping bad candidate")
	}
	if !st.postedIDs["good"] {
		t.Fatal("expected good meme to be marked as posted")
	}
}

func TestRunOnce_AllCandidatesFail(t *testing.T) {
	bad := photoMeme("x", "http://127.0.0.1:1/unreachable.jpg")
	src := &mockSource{memes: []meme.Meme{bad}}
	pub := &mockPublisher{}
	st := newMockStore()
	cfg := testCfg("")
	a := New(cfg, http.DefaultClient, src, pub, st, slog.Default())

	published, err := a.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if published {
		t.Fatal("expected published=false when all candidates fail")
	}
}

func TestRunOnce_PublisherError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("img"))
	}))
	defer srv.Close()

	src := &mockSource{memes: []meme.Meme{photoMeme("p1", srv.URL+"/image.jpg")}}
	pub := &mockPublisher{err: errors.New("telegram down")}
	st := newMockStore()
	cfg := testCfg(srv.URL)
	a := New(cfg, srv.Client(), src, pub, st, slog.Default())

	published, err := a.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if published {
		t.Fatal("expected published=false when publisher fails")
	}
}

func TestRunOnce_MarkPostedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("img"))
	}))
	defer srv.Close()

	src := &mockSource{memes: []meme.Meme{photoMeme("p1", srv.URL+"/image.jpg")}}
	pub := &mockPublisher{}
	st := newMockStore()
	st.markErr = errors.New("db error")
	cfg := testCfg(srv.URL)
	a := New(cfg, srv.Client(), src, pub, st, slog.Default())

	// MarkPosted error is returned as a skip (tryPublish returns error)
	published, err := a.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if published {
		t.Fatal("expected published=false when MarkPosted fails")
	}
}

// ── TryRunOnce ────────────────────────────────────────────────────────────────

func TestTryRunOnce_LockedReturnsBusy(t *testing.T) {
	// Lock the mutex to simulate a running publication.
	src := &mockSource{}
	pub := &mockPublisher{}
	st := newMockStore()
	cfg := testCfg("")
	a := New(cfg, http.DefaultClient, src, pub, st, slog.Default())
	a.mu.Lock()

	_, err := a.TryRunOnce(context.Background())
	a.mu.Unlock()

	if !errors.Is(err, ErrPublicationRunning) {
		t.Fatalf("expected ErrPublicationRunning, got %v", err)
	}
}

func TestTryRunOnce_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("img"))
	}))
	defer srv.Close()

	src := &mockSource{memes: []meme.Meme{photoMeme("try1", srv.URL+"/img.jpg")}}
	pub := &mockPublisher{}
	st := newMockStore()
	cfg := testCfg(srv.URL)
	a := New(cfg, srv.Client(), src, pub, st, slog.Default())

	published, err := a.TryRunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !published {
		t.Fatal("expected published=true")
	}
}

// ── downloadMedia for album ───────────────────────────────────────────────────

func TestDownloadMedia_Album(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("img"))
	}))
	defer srv.Close()

	candidate := meme.Meme{
		ID:        "gal",
		Kind:      meme.MediaKindAlbum,
		MediaURLs: []string{srv.URL + "/1.jpg", srv.URL + "/2.jpg", srv.URL + "/3.jpg"},
	}
	cfg := testCfg(srv.URL)
	a := New(cfg, srv.Client(), &mockSource{}, &mockPublisher{}, newMockStore(), slog.Default())

	items, err := a.downloadMedia(context.Background(), candidate, 1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	for _, item := range items {
		if item.Kind != meme.MediaKindPhoto {
			t.Errorf("album item kind = %q, want photo", item.Kind)
		}
	}
}

func TestDownloadMedia_AlbumPartialFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail.jpg" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("img"))
	}))
	defer srv.Close()

	candidate := meme.Meme{
		ID:        "gal2",
		Kind:      meme.MediaKindAlbum,
		MediaURLs: []string{srv.URL + "/ok.jpg", srv.URL + "/fail.jpg"},
	}
	cfg := testCfg(srv.URL)
	a := New(cfg, srv.Client(), &mockSource{}, &mockPublisher{}, newMockStore(), slog.Default())

	_, err := a.downloadMedia(context.Background(), candidate, 1024*1024)
	if err == nil {
		t.Fatal("expected error when one album item fails")
	}
}

func TestDownloadMedia_ContextCancelled(t *testing.T) {
	cfg := testCfg("")
	a := New(cfg, http.DefaultClient, &mockSource{}, &mockPublisher{}, newMockStore(), slog.Default())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	candidate := photoMeme("x", "http://127.0.0.1:1/unreachable.jpg")
	_, err := a.downloadMedia(ctx, candidate, 1024*1024)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}
