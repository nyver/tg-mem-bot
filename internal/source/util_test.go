package source

import (
	"log/slog"
	"net/http"
	"testing"

	"memtgbot/internal/config"
	"memtgbot/internal/meme"
	"memtgbot/internal/store"
)

// ── summarizeBody ───────────────────────────────────────────────────────────

func TestSummarizeBody(t *testing.T) {
	cases := []struct {
		name  string
		input []byte
		want  string
	}{
		{"empty", []byte(""), "empty response body"},
		{"whitespace only", []byte("   "), "empty response body"},
		{"html body tag", []byte("<html><body>error</body></html>"), "html response body"},
		{"HTML uppercase", []byte("<HTML><BODY>x</BODY></HTML>"), "html response body"},
		{"normal short", []byte(`{"error":"bad"}`), `{"error":"bad"}`},
		{"truncated at 300", []byte(string(make([]byte, 350))), string(make([]byte, 300)) + "..."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := summarizeBody(tc.input)
			if got != tc.want {
				t.Fatalf("summarizeBody() = %q, want %q", got, tc.want)
			}
		})
	}
}

// ── sortMemes ───────────────────────────────────────────────────────────────

func TestSortMemes(t *testing.T) {
	items := []meme.Meme{
		{ID: "a", Score: 5},
		{ID: "b", Score: 100},
		{ID: "c", Score: 1},
		{ID: "d", Score: 50},
	}
	sortMemes(items)
	want := []string{"b", "d", "a", "c"}
	for i, w := range want {
		if items[i].ID != w {
			t.Errorf("pos %d: got %s, want %s", i, items[i].ID, w)
		}
	}
}

func TestSortMemes_Empty(t *testing.T) {
	sortMemes(nil)
	sortMemes([]meme.Meme{})
}

// ── mediaKind ───────────────────────────────────────────────────────────────

func TestMediaKind(t *testing.T) {
	cases := []struct {
		rawURL   string
		postHint string
		wantKind meme.MediaKind
		wantOK   bool
	}{
		{"https://example.com/a.jpg", "", meme.MediaKindPhoto, true},
		{"https://example.com/a.jpeg", "", meme.MediaKindPhoto, true},
		{"https://example.com/a.png", "", meme.MediaKindPhoto, true},
		{"https://example.com/a.PNG", "", meme.MediaKindPhoto, true},
		{"https://example.com/img", "image", meme.MediaKindPhoto, true},
		{"https://example.com/a.gif", "", meme.MediaKindAnimation, true},
		{"https://example.com/a.gifv", "", meme.MediaKindAnimation, true},
		{"https://example.com/a.mp4", "", meme.MediaKindAnimation, true},
		{"https://example.com/a.mp4?q=1", "", meme.MediaKindAnimation, true},
		{"https://example.com/video", "", "", false},
		{"https://example.com/a.webm", "", "", false},
	}
	for _, tc := range cases {
		kind, url, ok := mediaKind(tc.rawURL, tc.postHint)
		if ok != tc.wantOK {
			t.Errorf("mediaKind(%q, %q) ok=%v want %v", tc.rawURL, tc.postHint, ok, tc.wantOK)
			continue
		}
		if ok && kind != tc.wantKind {
			t.Errorf("mediaKind(%q) kind=%v want %v", tc.rawURL, kind, tc.wantKind)
		}
		if ok && url == "" {
			t.Errorf("mediaKind(%q) returned empty URL", tc.rawURL)
		}
	}
}

func TestMediaKind_GifvConvertsToMp4(t *testing.T) {
	_, url, ok := mediaKind("https://i.imgur.com/abc.gifv", "")
	if !ok {
		t.Fatal("expected ok")
	}
	if url != "https://i.imgur.com/abc.mp4" {
		t.Fatalf("url = %q, want .mp4", url)
	}
}

// ── nineGAGPermalink ─────────────────────────────────────────────────────────

func TestNineGAGPermalink(t *testing.T) {
	cases := []struct {
		post nineGAGPost
		want string
	}{
		{nineGAGPost{ID: "abc", URL: "https://9gag.com/gag/abc"}, "https://9gag.com/gag/abc"},
		{nineGAGPost{ID: "abc", URL: "http://9gag.com/gag/abc"}, "http://9gag.com/gag/abc"},
		{nineGAGPost{ID: "abc", URL: "/gag/abc"}, "https://9gag.com/gag/abc"},
		{nineGAGPost{ID: "abc", URL: ""}, "https://9gag.com/gag/abc"},
	}
	for _, tc := range cases {
		got := nineGAGPermalink(tc.post)
		if got != tc.want {
			t.Errorf("nineGAGPermalink(%+v) = %q, want %q", tc.post, got, tc.want)
		}
	}
}

// ── redditPermalink ──────────────────────────────────────────────────────────

func TestRedditPermalink(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"", "https://www.reddit.com"},
		{"/r/memes/comments/abc/", "https://www.reddit.com/r/memes/comments/abc/"},
		{"https://www.reddit.com/r/memes/", "https://www.reddit.com/r/memes/"},
		{"http://old.reddit.com/r/memes/", "http://old.reddit.com/r/memes/"},
	}
	for _, tc := range cases {
		got := redditPermalink(tc.path)
		if got != tc.want {
			t.Errorf("redditPermalink(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// ── redditIDFromLink ─────────────────────────────────────────────────────────

func TestRedditIDFromLink(t *testing.T) {
	cases := []struct {
		link string
		want string
	}{
		{"https://www.reddit.com/r/memes/comments/abc123/title/", "abc123"},
		{"https://www.reddit.com/r/memes/comments/xyz/", "xyz"},
		{"https://www.reddit.com/r/memes/", ""},
		{"", ""},
		{"https://example.com/no-comments/", ""},
	}
	for _, tc := range cases {
		got := redditIDFromLink(tc.link)
		if got != tc.want {
			t.Errorf("redditIDFromLink(%q) = %q, want %q", tc.link, got, tc.want)
		}
	}
}

// ── rssMediaURL ──────────────────────────────────────────────────────────────

func TestRSSMediaURL(t *testing.T) {
	desc := `<p><a href="https://www.reddit.com/r/memes/comments/abc123/title/">post</a>  ` +
		`<img src="https://i.redd.it/image.jpg" /></p>`
	url, kind, ok := rssMediaURL(desc)
	if !ok {
		t.Fatal("expected match")
	}
	if kind != meme.MediaKindPhoto {
		t.Fatalf("kind = %q, want photo", kind)
	}
	if url == "" {
		t.Fatal("empty url")
	}
}

func TestRSSMediaURL_NoMatch(t *testing.T) {
	_, _, ok := rssMediaURL("<p>No media here</p>")
	if ok {
		t.Fatal("expected no match")
	}
}

func TestRSSMediaURL_StripTrailingPunctuation(t *testing.T) {
	desc := `check this out: https://example.com/meme.gif.`
	_, kind, ok := rssMediaURL(desc)
	if !ok {
		t.Fatal("expected match after stripping trailing dot")
	}
	if kind != meme.MediaKindAnimation {
		t.Fatalf("kind = %q, want animation", kind)
	}
}

// ── rssItemToMeme ────────────────────────────────────────────────────────────

func TestRSSItemToMeme_Valid(t *testing.T) {
	item := redditRSSItem{
		Title:       "Funny meme",
		Link:        "https://www.reddit.com/r/memes/comments/abc123/funny_meme/",
		Description: `<img src="https://i.redd.it/photo.jpg" />`,
	}
	m, reason := rssItemToMeme(item, "memes", 10)
	if reason != "" {
		t.Fatalf("unexpected reason %q", reason)
	}
	if m.ID != "abc123" {
		t.Fatalf("ID = %q", m.ID)
	}
	if m.Score != 10 {
		t.Fatalf("Score = %d", m.Score)
	}
}

func TestRSSItemToMeme_MissingID(t *testing.T) {
	item := redditRSSItem{Link: "https://www.reddit.com/r/memes/"}
	_, reason := rssItemToMeme(item, "memes", 1)
	if reason != "missing_id" {
		t.Fatalf("reason = %q, want missing_id", reason)
	}
}

func TestRSSItemToMeme_UnsupportedMedia(t *testing.T) {
	item := redditRSSItem{
		Link:        "https://www.reddit.com/r/memes/comments/abc/title/",
		Description: "<p>no media url here</p>",
	}
	_, reason := rssItemToMeme(item, "memes", 1)
	if reason != "unsupported_media" {
		t.Fatalf("reason = %q, want unsupported_media", reason)
	}
}

// ── source.New ───────────────────────────────────────────────────────────────

func TestSourceNew_9GAG(t *testing.T) {
	cfg := config.Config{
		MemeSource:  config.MemeSource9GAG,
		NineGAGType: "hot",
		PostLimit:   10,
		RetryMax:    2,
	}
	src, err := New(cfg, http.DefaultClient, store.NoopChecker{}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	if src == nil {
		t.Fatal("expected non-nil source")
	}
}

func TestSourceNew_RedditPublic(t *testing.T) {
	cfg := config.Config{
		MemeSource:      config.MemeSourceReddit,
		RedditMode:      config.RedditModePublic,
		RedditUserAgent: "test/1.0",
		Subreddits:      []string{"memes"},
		PostLimit:       10,
		RetryMax:        2,
	}
	src, err := New(cfg, http.DefaultClient, store.NoopChecker{}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	if src == nil {
		t.Fatal("expected non-nil source")
	}
}

func TestSourceNew_RedditOAuth(t *testing.T) {
	cfg := config.Config{
		MemeSource:         config.MemeSourceReddit,
		RedditMode:         config.RedditModeOAuth,
		RedditUserAgent:    "test/1.0",
		RedditClientID:     "id",
		RedditClientSecret: "secret",
		RedditUsername:     "user",
		RedditPassword:     "pass",
		Subreddits:         []string{"memes"},
		PostLimit:          10,
		RetryMax:           2,
	}
	src, err := New(cfg, http.DefaultClient, store.NoopChecker{}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	if src == nil {
		t.Fatal("expected non-nil source")
	}
}

func TestSourceNew_InvalidSource(t *testing.T) {
	cfg := config.Config{MemeSource: "invalid"}
	_, err := New(cfg, http.DefaultClient, store.NoopChecker{}, slog.Default())
	if err == nil {
		t.Fatal("expected error for invalid source")
	}
}

// ── nineGAGMedia ─────────────────────────────────────────────────────────────

func TestNineGAGMedia(t *testing.T) {
	images := map[string]nineGAGImage{
		"image700": {URL: "https://img.9gag.com/photo/abc_700b.jpg"},
	}
	url, kind, ok := nineGAGMedia(images)
	if !ok {
		t.Fatal("expected ok")
	}
	if kind != meme.MediaKindPhoto {
		t.Fatalf("kind = %q", kind)
	}
	if url == "" {
		t.Fatal("empty url")
	}
}

func TestNineGAGMedia_AnimatedFallback(t *testing.T) {
	images := map[string]nineGAGImage{
		"image460sv": {URL: "https://img.9gag.com/photo/abc_460sv.mp4"},
	}
	_, kind, ok := nineGAGMedia(images)
	if !ok {
		t.Fatal("expected ok")
	}
	if kind != meme.MediaKindAnimation {
		t.Fatalf("kind = %q, want animation", kind)
	}
}

func TestNineGAGMedia_NoMatch(t *testing.T) {
	_, _, ok := nineGAGMedia(map[string]nineGAGImage{
		"image700": {URL: ""},
	})
	if ok {
		t.Fatal("expected no match for empty URL")
	}
}

// ── galleryURLs ──────────────────────────────────────────────────────────────

func TestGalleryURLs_SkipsMissingMetadata(t *testing.T) {
	p := redditPost{}
	p.GalleryData.Items = []struct {
		MediaID string `json:"media_id"`
	}{
		{MediaID: "present"},
		{MediaID: "missing"},
	}
	p.MediaMetadata = map[string]redditMediaMetaItem{
		"present": {S: struct{ U string `json:"u"` }{U: "https://i.redd.it/img.jpg"}},
	}
	urls := galleryURLs(p)
	if len(urls) != 1 {
		t.Fatalf("len = %d, want 1", len(urls))
	}
}

func TestGalleryURLs_CapsAtMaxItems(t *testing.T) {
	p := redditPost{}
	items := make([]struct {
		MediaID string `json:"media_id"`
	}, 15)
	meta := make(map[string]redditMediaMetaItem)
	for i := range items {
		id := string(rune('a' + i))
		items[i].MediaID = id
		meta[id] = redditMediaMetaItem{S: struct{ U string `json:"u"` }{U: "https://i.redd.it/" + id + ".jpg"}}
	}
	p.GalleryData.Items = items
	p.MediaMetadata = meta

	urls := galleryURLs(p)
	if len(urls) != meme.AlbumMaxItems {
		t.Fatalf("len = %d, want %d", len(urls), meme.AlbumMaxItems)
	}
}
