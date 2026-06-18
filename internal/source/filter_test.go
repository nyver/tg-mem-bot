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
		{"video", redditPost{ID: "1", URL: "https://i.redd.it/a.jpg", IsVideo: true}},
		{"gallery", redditPost{ID: "1", URL: "https://i.redd.it/a.jpg", IsGallery: true}},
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
