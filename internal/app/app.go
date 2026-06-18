package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"memtgbot/internal/config"
	"memtgbot/internal/meme"
	"memtgbot/internal/publisher"
	"memtgbot/internal/source"
	"memtgbot/internal/store"
)

var ErrPublicationRunning = errors.New("publication is already running")

type App struct {
	cfg       config.Config
	client    *http.Client
	source    source.MemeSource
	publisher publisher.Publisher
	store     store.Store
	log       *slog.Logger
	mu        sync.Mutex
}

func New(cfg config.Config, client *http.Client, src source.MemeSource, pub publisher.Publisher, st store.Store, log *slog.Logger) *App {
	return &App{
		cfg:       cfg,
		client:    client,
		source:    src,
		publisher: pub,
		store:     st,
		log:       log,
	}
}

func (a *App) RunOnce(ctx context.Context) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.runOnceLocked(ctx)
}

func (a *App) TryRunOnce(ctx context.Context) (bool, error) {
	if !a.mu.TryLock() {
		return false, ErrPublicationRunning
	}
	defer a.mu.Unlock()

	return a.runOnceLocked(ctx)
}

func (a *App) runOnceLocked(ctx context.Context) (bool, error) {
	candidates, err := a.source.Top(ctx, a.cfg.Subreddits)
	if err != nil {
		return false, fmt.Errorf("load reddit candidates: %w", err)
	}
	if len(candidates) == 0 {
		a.log.Info("no valid reddit candidates")
		return false, nil
	}

	maxBytes := a.cfg.MaxMediaMB * 1024 * 1024
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if err := a.tryPublish(ctx, candidate, maxBytes); err != nil {
			a.log.Warn("skip candidate after publish attempt failed",
				"id", candidate.ID,
				"subreddit", candidate.Subreddit,
				"score", candidate.Score,
				"error", err,
			)
			continue
		}
		a.log.Info("published meme",
			"id", candidate.ID,
			"subreddit", candidate.Subreddit,
			"score", candidate.Score,
			"kind", candidate.Kind,
		)
		return true, nil
	}
	a.log.Info("no candidate could be published")
	return false, nil
}

func (a *App) tryPublish(ctx context.Context, candidate meme.Meme, maxBytes int64) error {
	items, err := a.downloadMedia(ctx, candidate, maxBytes)
	if err != nil {
		return err
	}
	if err := a.publisher.Publish(ctx, candidate, items); err != nil {
		return fmt.Errorf("publish to telegram: %w", err)
	}
	if err := a.store.MarkPosted(ctx, candidate.ID); err != nil {
		return fmt.Errorf("mark posted: %w", err)
	}
	return nil
}

func (a *App) downloadMedia(ctx context.Context, candidate meme.Meme, maxBytes int64) ([]publisher.MediaItem, error) {
	if candidate.Kind != meme.MediaKindAlbum {
		data, err := publisher.DownloadMedia(ctx, a.client, candidate.MediaURL, maxBytes, a.cfg.RetryMax, a.cfg.RedditUserAgent)
		if err != nil {
			return nil, fmt.Errorf("download media: %w", err)
		}
		return []publisher.MediaItem{{Kind: candidate.Kind, Data: data}}, nil
	}

	items := make([]publisher.MediaItem, 0, len(candidate.MediaURLs))
	for i, u := range candidate.MediaURLs {
		data, err := publisher.DownloadMedia(ctx, a.client, u, maxBytes, a.cfg.RetryMax, a.cfg.RedditUserAgent)
		if err != nil {
			return nil, fmt.Errorf("download album item %d: %w", i, err)
		}
		items = append(items, publisher.MediaItem{Kind: meme.MediaKindPhoto, Data: data})
	}
	return items, nil
}
