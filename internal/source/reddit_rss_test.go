package source

import (
	"testing"

	"memtgbot/internal/meme"
)

func TestRSSItemToMeme(t *testing.T) {
	item := redditRSSItem{
		Title:       "funny meme",
		Link:        "https://www.reddit.com/r/memes/comments/abc123/funny_meme/",
		Description: `&lt;a href="https://i.redd.it/example.jpg"&gt;image&lt;/a&gt;`,
	}

	got, reason := rssItemToMeme(item, "memes", 10)
	if reason != "" {
		t.Fatalf("unexpected filter reason %q", reason)
	}
	if got.ID != "abc123" {
		t.Fatalf("ID = %q, want abc123", got.ID)
	}
	if got.MediaURL != "https://i.redd.it/example.jpg" {
		t.Fatalf("MediaURL = %q", got.MediaURL)
	}
	if got.Kind != meme.MediaKindPhoto {
		t.Fatalf("Kind = %q, want photo", got.Kind)
	}
}
