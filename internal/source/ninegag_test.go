package source

import (
	"testing"

	"memtgbot/internal/meme"
)

func TestNineGAGPostToMeme(t *testing.T) {
	post := nineGAGPost{
		ID:    "abc123",
		Title: "fresh meme",
		URL:   "/gag/abc123",
		Images: map[string]nineGAGImage{
			"image700": {URL: "https://img-9gag-fun.9cache.com/photo/abc_700b.jpg"},
		},
	}

	got, reason := nineGAGPostToMeme(post, 10)
	if reason != "" {
		t.Fatalf("unexpected reason %q", reason)
	}
	if got.ID != "9gag_abc123" {
		t.Fatalf("ID = %q", got.ID)
	}
	if got.Kind != meme.MediaKindPhoto {
		t.Fatalf("Kind = %q, want photo", got.Kind)
	}
	if got.Permalink != "https://9gag.com/gag/abc123" {
		t.Fatalf("Permalink = %q", got.Permalink)
	}
}
