package source

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"memtgbot/internal/meme"
	"memtgbot/internal/store"
)

// urlReplaceTransport rewrites request URLs from one host prefix to another,
// allowing tests to intercept hardcoded API URLs.
type urlReplaceTransport struct {
	replacements map[string]string
	base         http.RoundTripper
}

func (rt *urlReplaceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	reqURL := req.URL.String()
	for old, newBase := range rt.replacements {
		if strings.HasPrefix(reqURL, old) {
			replaced := strings.Replace(reqURL, old, newBase, 1)
			newURL, err := url.Parse(replaced)
			if err != nil {
				return nil, err
			}
			req2 := req.Clone(req.Context())
			req2.URL = newURL
			req2.Host = newURL.Host
			return rt.base.RoundTrip(req2)
		}
	}
	return rt.base.RoundTrip(req)
}

// ── redditBase.fetchTop ───────────────────────────────────────────────────────

func redditListingJSON(posts ...redditPost) string {
	type child struct {
		Data redditPost `json:"data"`
	}
	type data struct {
		Children []child `json:"children"`
	}
	type listing struct {
		Data data `json:"data"`
	}
	children := make([]child, len(posts))
	for i, p := range posts {
		children[i] = child{Data: p}
	}
	b, _ := json.Marshal(listing{Data: data{Children: children}})
	return string(b)
}

func testBase(client *http.Client) redditBase {
	return redditBase{
		client:    client,
		userAgent: "test/1.0",
		topPeriod: "day",
		postLimit: 25,
		posted:    store.NoopChecker{},
		log:       slog.Default(),
	}
}

func TestFetchTop_Success(t *testing.T) {
	post := redditPost{
		ID: "abc", Title: "funny", Subreddit: "memes",
		Permalink: "/r/memes/comments/abc/funny/",
		URL: "https://i.redd.it/abc.jpg", Score: 100,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON(post))
	}))
	defer srv.Close()

	b := testBase(srv.Client())
	memes, err := b.fetchTop(context.Background(), srv.URL+"/r/memes/top.json", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 1 {
		t.Fatalf("expected 1 meme, got %d", len(memes))
	}
	if memes[0].ID != "abc" {
		t.Fatalf("ID = %q", memes[0].ID)
	}
}

func TestFetchTop_FilteredPosts(t *testing.T) {
	posts := []redditPost{
		{ID: "ok", Title: "ok", Subreddit: "memes", URL: "https://i.redd.it/ok.jpg", Score: 100},
		{ID: "nsfw", URL: "https://i.redd.it/nsfw.jpg", Over18: true},
		{ID: "stickied", URL: "https://i.redd.it/s.jpg", Stickied: true},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON(posts...))
	}))
	defer srv.Close()

	b := testBase(srv.Client())
	memes, err := b.fetchTop(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 1 || memes[0].ID != "ok" {
		t.Fatalf("expected 1 meme 'ok', got %+v", memes)
	}
}

func TestFetchTop_Non2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprintln(w, `{"error":"Forbidden"}`)
	}))
	defer srv.Close()

	b := testBase(srv.Client())
	_, err := b.fetchTop(context.Background(), srv.URL, "")
	if err == nil {
		t.Fatal("expected error for 403")
	}
}

func TestFetchTop_AlreadyPosted(t *testing.T) {
	post := redditPost{
		ID: "old", Subreddit: "memes",
		URL: "https://i.redd.it/old.jpg", Score: 50,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON(post))
	}))
	defer srv.Close()

	type alwaysPosted struct{}
	alwaysPosted_ := alwaysPosted{}
	_ = alwaysPosted_

	// Use a checker that says "old" is already posted.
	type seenChecker struct{}
	b := redditBase{
		client:    srv.Client(),
		userAgent: "test/1.0",
		topPeriod: "day",
		postLimit: 25,
		posted:    &mockPostedChecker{posted: map[string]bool{"old": true}},
		log:       slog.Default(),
	}
	memes, err := b.fetchTop(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 0 {
		t.Fatalf("expected 0 memes (already posted), got %d", len(memes))
	}
}

type mockPostedChecker struct {
	posted map[string]bool
	err    error
}

func (m *mockPostedChecker) AlreadyPosted(_ context.Context, id string) (bool, error) {
	return m.posted[id], m.err
}

func TestFetchTop_CheckerError(t *testing.T) {
	post := redditPost{
		ID: "p1", Subreddit: "memes",
		URL: "https://i.redd.it/img.jpg", Score: 50,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON(post))
	}))
	defer srv.Close()

	b := redditBase{
		client:    srv.Client(),
		userAgent: "test/1.0",
		topPeriod: "day",
		postLimit: 25,
		posted:    &mockPostedChecker{err: fmt.Errorf("db error")},
		log:       slog.Default(),
	}
	_, err := b.fetchTop(context.Background(), srv.URL, "")
	if err == nil {
		t.Fatal("expected error from checker")
	}
}

// ── redditBase.fetchTopRSS ────────────────────────────────────────────────────

func rssXML(items ...redditRSSItem) string {
	type channel struct {
		Items []redditRSSItem `xml:"item"`
	}
	type rss struct {
		Channel channel `xml:"channel"`
	}
	r := rss{Channel: channel{Items: items}}
	b, _ := json.Marshal(r) // wrong encoding, use manual construction
	_ = b

	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel>`)
	for _, item := range items {
		sb.WriteString(fmt.Sprintf(`<item><title>%s</title><link>%s</link><description>%s</description></item>`,
			item.Title, item.Link, item.Description))
	}
	sb.WriteString(`</channel></rss>`)
	return sb.String()
}

func TestFetchTopRSS_Success(t *testing.T) {
	item := redditRSSItem{
		Title:       "funny rss meme",
		Link:        "https://www.reddit.com/r/memes/comments/rss1/funny_rss_meme/",
		Description: `&lt;img src="https://i.redd.it/rss.jpg" /&gt;`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintln(w, rssXML(item))
	}))
	defer srv.Close()

	b := testBase(srv.Client())
	memes, err := b.fetchTopRSS(context.Background(), srv.URL+"/r/memes/top/.rss", "memes")
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 1 {
		t.Fatalf("expected 1 meme, got %d", len(memes))
	}
	if memes[0].ID != "rss1" {
		t.Fatalf("ID = %q", memes[0].ID)
	}
}

func TestFetchTopRSS_Non2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	b := testBase(srv.Client())
	_, err := b.fetchTopRSS(context.Background(), srv.URL, "memes")
	if err == nil {
		t.Fatal("expected error for 404")
	}
}

func TestFetchTopRSS_InvalidXML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprintln(w, `<not valid xml`)
	}))
	defer srv.Close()

	b := testBase(srv.Client())
	_, err := b.fetchTopRSS(context.Background(), srv.URL, "memes")
	if err == nil {
		t.Fatal("expected error for invalid XML")
	}
}

func TestFetchTopRSS_AlreadyPosted(t *testing.T) {
	item := redditRSSItem{
		Title:       "posted",
		Link:        "https://www.reddit.com/r/memes/comments/already1/posted/",
		Description: `<img src="https://i.redd.it/img.jpg" />`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintln(w, rssXML(item))
	}))
	defer srv.Close()

	b := redditBase{
		client:    srv.Client(),
		userAgent: "test/1.0",
		topPeriod: "day",
		postLimit: 25,
		posted:    &mockPostedChecker{posted: map[string]bool{"already1": true}},
		log:       slog.Default(),
	}
	memes, err := b.fetchTopRSS(context.Background(), srv.URL, "memes")
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 0 {
		t.Fatalf("expected 0 memes (already posted), got %d", len(memes))
	}
}

// ── nineGAGSource.Top ─────────────────────────────────────────────────────────

func nineGAGResponseJSON(posts ...nineGAGPost) string {
	type data struct {
		Posts []nineGAGPost `json:"posts"`
	}
	type resp struct {
		Data data `json:"data"`
	}
	b, _ := json.Marshal(resp{Data: data{Posts: posts}})
	return string(b)
}

func TestNineGAGTop_Success(t *testing.T) {
	post := nineGAGPost{
		ID:    "funny1",
		Title: "so funny",
		URL:   "https://9gag.com/gag/funny1",
		Images: map[string]nineGAGImage{
			"image700": {URL: "https://img.9gag.com/photo/funny1_700b.jpg"},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, nineGAGResponseJSON(post))
	}))
	defer srv.Close()

	src := &nineGAGSource{
		client: &http.Client{
			Transport: &urlReplaceTransport{
				replacements: map[string]string{
					"https://9gag.com": srv.URL,
				},
				base: srv.Client().Transport,
			},
		},
		feedType:  "hot",
		postLimit: 10,
		posted:    store.NoopChecker{},
		log:       slog.Default(),
	}

	memes, err := src.Top(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 1 {
		t.Fatalf("expected 1 meme, got %d", len(memes))
	}
	if memes[0].Kind != meme.MediaKindPhoto {
		t.Fatalf("kind = %q", memes[0].Kind)
	}
}

func TestNineGAGTop_Non2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	src := &nineGAGSource{
		client: &http.Client{
			Transport: &urlReplaceTransport{
				replacements: map[string]string{"https://9gag.com": srv.URL},
				base:         srv.Client().Transport,
			},
		},
		feedType:  "hot",
		postLimit: 10,
		posted:    store.NoopChecker{},
		log:       slog.Default(),
	}

	_, err := src.Top(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for 503")
	}
}

func TestNineGAGTop_AlreadyPosted(t *testing.T) {
	post := nineGAGPost{
		ID:    "old1",
		Title: "old meme",
		Images: map[string]nineGAGImage{
			"image700": {URL: "https://img.9gag.com/photo/old1_700b.jpg"},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, nineGAGResponseJSON(post))
	}))
	defer srv.Close()

	src := &nineGAGSource{
		client: &http.Client{
			Transport: &urlReplaceTransport{
				replacements: map[string]string{"https://9gag.com": srv.URL},
				base:         srv.Client().Transport,
			},
		},
		feedType:  "hot",
		postLimit: 10,
		posted:    &mockPostedChecker{posted: map[string]bool{"9gag_old1": true}},
		log:       slog.Default(),
	}

	memes, err := src.Top(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 0 {
		t.Fatalf("expected 0 memes (already posted), got %d", len(memes))
	}
}

// ── redditPublicSource.Top ────────────────────────────────────────────────────

func newRedditPublicSource(client *http.Client) *redditPublicSource {
	return &redditPublicSource{
		redditBase: redditBase{
			client:    client,
			userAgent: "test/1.0",
			topPeriod: "day",
			postLimit: 25,
			posted:    store.NoopChecker{},
			log:       slog.Default(),
		},
	}
}

func TestRedditPublicTop_Success(t *testing.T) {
	post := redditPost{
		ID: "pub1", Title: "public meme", Subreddit: "memes",
		Permalink: "/r/memes/comments/pub1/public_meme/",
		URL: "https://i.redd.it/pub1.jpg", Score: 200,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON(post))
	}))
	defer srv.Close()

	redirectClient := &http.Client{
		Transport: &urlReplaceTransport{
			replacements: map[string]string{
				"https://www.reddit.com": srv.URL,
				"https://api.reddit.com": srv.URL,
				"https://old.reddit.com": srv.URL,
			},
			base: srv.Client().Transport,
		},
	}
	src := newRedditPublicSource(redirectClient)
	memes, err := src.Top(context.Background(), []string{"memes"})
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 1 {
		t.Fatalf("expected 1 meme, got %d", len(memes))
	}
}

func TestRedditPublicTop_AllFail(t *testing.T) {
	// Server returns 403 for all requests → all JSON and RSS endpoints fail.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	redirectClient := &http.Client{
		Transport: &urlReplaceTransport{
			replacements: map[string]string{
				"https://www.reddit.com": srv.URL,
				"https://api.reddit.com": srv.URL,
				"https://old.reddit.com": srv.URL,
			},
			base: srv.Client().Transport,
		},
	}
	src := newRedditPublicSource(redirectClient)
	_, err := src.Top(context.Background(), []string{"memes"})
	if err == nil {
		t.Fatal("expected error when all endpoints fail")
	}
}

func TestRedditPublicTop_MultiSubreddit(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		post := redditPost{
			ID: fmt.Sprintf("m%d", calls), Subreddit: "test",
			URL: "https://i.redd.it/img.jpg", Score: 100,
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON(post))
	}))
	defer srv.Close()

	redirectClient := &http.Client{
		Transport: &urlReplaceTransport{
			replacements: map[string]string{
				"https://www.reddit.com": srv.URL,
				"https://api.reddit.com": srv.URL,
				"https://old.reddit.com": srv.URL,
			},
			base: srv.Client().Transport,
		},
	}
	src := newRedditPublicSource(redirectClient)
	memes, err := src.Top(context.Background(), []string{"memes", "dankmemes"})
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) < 2 {
		t.Fatalf("expected at least 2 memes from 2 subreddits, got %d", len(memes))
	}
}

// ── redditOAuthSource ─────────────────────────────────────────────────────────

func TestRedditOAuthBearer_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/access_token" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintln(w, `{"access_token":"fake_token","expires_in":3600}`)
			return
		}
		post := redditPost{
			ID: "oauth1", Subreddit: "memes",
			URL: "https://i.redd.it/oauth1.jpg", Score: 100,
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON(post))
	}))
	defer srv.Close()

	src := &redditOAuthSource{
		redditBase: redditBase{
			client: &http.Client{
				Transport: &urlReplaceTransport{
					replacements: map[string]string{
						"https://www.reddit.com": srv.URL,
						"https://oauth.reddit.com": srv.URL,
					},
					base: srv.Client().Transport,
				},
			},
			userAgent: "test/1.0",
			topPeriod: "day",
			postLimit: 25,
			posted:    store.NoopChecker{},
			log:       slog.Default(),
		},
		clientID:     "id",
		clientSecret: "secret",
		username:     "user",
		password:     "pass",
	}

	memes, err := src.Top(context.Background(), []string{"memes"})
	if err != nil {
		t.Fatal(err)
	}
	if len(memes) != 1 {
		t.Fatalf("expected 1 meme, got %d", len(memes))
	}
}

func TestRedditOAuthBearer_TokenCached(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/access_token" {
			calls++
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintln(w, `{"access_token":"cached_token","expires_in":3600}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, redditListingJSON())
	}))
	defer srv.Close()

	src := &redditOAuthSource{
		redditBase: redditBase{
			client: &http.Client{
				Transport: &urlReplaceTransport{
					replacements: map[string]string{
						"https://www.reddit.com":  srv.URL,
						"https://oauth.reddit.com": srv.URL,
					},
					base: srv.Client().Transport,
				},
			},
			userAgent: "test/1.0",
			topPeriod: "day",
			postLimit: 25,
			posted:    store.NoopChecker{},
			log:       slog.Default(),
		},
		clientID: "id", clientSecret: "secret",
		username: "user", password: "pass",
	}

	// Call twice: token should be fetched only once.
	src.Top(context.Background(), []string{"memes"})
	src.Top(context.Background(), []string{"memes"})
	if calls != 1 {
		t.Fatalf("expected 1 token fetch, got %d", calls)
	}
}

func TestRedditOAuthBearer_Non2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	src := &redditOAuthSource{
		redditBase: redditBase{
			client: &http.Client{
				Transport: &urlReplaceTransport{
					replacements: map[string]string{"https://www.reddit.com": srv.URL},
					base:         srv.Client().Transport,
				},
			},
			userAgent: "test/1.0",
			posted:    store.NoopChecker{},
			log:       slog.Default(),
		},
		clientID: "id", clientSecret: "secret",
		username: "user", password: "pass",
	}

	_, err := src.Top(context.Background(), []string{"memes"})
	if err == nil {
		t.Fatal("expected error for 401")
	}
}
