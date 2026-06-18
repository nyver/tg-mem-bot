package source

import (
	"testing"

	"memtgbot/internal/meme"
)

func TestRedditPostToMemeFiltersUnsupportedPosts(t *testing.T) {
	tests := []struct {
		name string
		post redditPost
	}{
		{"nsfw", redditPost{ID: "1", URL: "https://i.redd.it/a.jpg", Over18: true}},
		{"stickied", redditPost{ID: "1", URL: "https://i.redd.it/a.jpg", Stickied: true}},
		{"spoiler", redditPost{ID: "1", URL: "https://i.redd.it/a.jpg", Spoiler: true}},
		{"video_no_url", redditPost{ID: "1", IsVideo: true}},    // no fallback_url → filtered
		{"gallery_empty", redditPost{ID: "1", IsGallery: true}}, // no media_metadata → filtered
		{"unsupported", redditPost{ID: "1", URL: "https://example.com/post"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, reason := tt.post.toMeme(false); reason == "" {
				t.Fatal("expected post to be filtered")
			}
		})
	}
}

func TestRedditPostToMemeDetectsMediaKind(t *testing.T) {
	post := redditPost{
		ID:        "abc",
		Title:     "title",
		Subreddit: "memes",
		Permalink: "/r/memes/comments/abc/title/",
		URL:       "https://i.imgur.com/a.gifv",
		Score:     42,
	}
	got, reason := post.toMeme(false)
	if reason != "" {
		t.Fatalf("unexpected filter reason %q", reason)
	}
	if got.Kind != meme.MediaKindAnimation {
		t.Fatalf("kind = %q, want animation", got.Kind)
	}
	if got.MediaURL != "https://i.imgur.com/a.mp4" {
		t.Fatalf("media url = %q", got.MediaURL)
	}
	if got.Permalink != "https://www.reddit.com/r/memes/comments/abc/title/" {
		t.Fatalf("permalink = %q", got.Permalink)
	}
}

func TestRedditPostToMemeVideo(t *testing.T) {
	post := redditPost{
		ID:        "vid1",
		Title:     "funny video",
		Subreddit: "funny",
		Permalink: "/r/funny/comments/vid1/funny_video/",
		IsVideo:   true,
		Score:     100,
	}
	post.Media.RedditVideo.FallbackURL = "https://v.redd.it/xxxx/DASH_720.mp4"

	got, reason := post.toMeme(false)
	if reason != "" {
		t.Fatalf("unexpected filter reason %q", reason)
	}
	if got.Kind != meme.MediaKindVideo {
		t.Fatalf("kind = %q, want video", got.Kind)
	}
	if got.MediaURL != "https://v.redd.it/xxxx/DASH_720.mp4" {
		t.Fatalf("media url = %q", got.MediaURL)
	}
}

func TestRedditPostToMemeGallery(t *testing.T) {
	post := redditPost{
		ID:        "gal1",
		Title:     "gallery post",
		Subreddit: "pics",
		Permalink: "/r/pics/comments/gal1/gallery_post/",
		IsGallery: true,
		Score:     200,
	}
	post.GalleryData.Items = []struct {
		MediaID string `json:"media_id"`
	}{
		{MediaID: "img1"},
		{MediaID: "img2"},
	}
	post.MediaMetadata = map[string]redditMediaMetaItem{
		"img1": {E: "Image", S: struct{ U string `json:"u"` }{U: "https://i.redd.it/img1.jpg?amp=1&amp;foo=bar"}},
		"img2": {E: "Image", S: struct{ U string `json:"u"` }{U: "https://i.redd.it/img2.jpg"}},
	}

	got, reason := post.toMeme(false)
	if reason != "" {
		t.Fatalf("unexpected filter reason %q", reason)
	}
	if got.Kind != meme.MediaKindAlbum {
		t.Fatalf("kind = %q, want album", got.Kind)
	}
	if len(got.MediaURLs) != 2 {
		t.Fatalf("len(MediaURLs) = %d, want 2", len(got.MediaURLs))
	}
	// HTML entity in first URL must be unescaped
	if got.MediaURLs[0] != "https://i.redd.it/img1.jpg?amp=1&foo=bar" {
		t.Fatalf("MediaURLs[0] = %q", got.MediaURLs[0])
	}
}
