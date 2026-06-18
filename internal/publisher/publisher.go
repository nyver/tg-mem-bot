package publisher

import (
	"context"

	"memtgbot/internal/meme"
)

// MediaItem carries the binary payload of a single media file.
// For album posts, Publish receives a slice with multiple items.
type MediaItem struct {
	Kind meme.MediaKind
	Data []byte
}

type Publisher interface {
	Publish(ctx context.Context, m meme.Meme, items []MediaItem) error
}
