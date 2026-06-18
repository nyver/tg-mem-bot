package publisher

import (
	"context"
	"io"

	"memtgbot/internal/meme"
)

type Publisher interface {
	Publish(ctx context.Context, m meme.Meme, media io.Reader, kind meme.MediaKind) error
}
