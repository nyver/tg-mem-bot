package source

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"memtgbot/internal/config"
	"memtgbot/internal/meme"
	"memtgbot/internal/store"
)

type MemeSource interface {
	Top(ctx context.Context, subreddits []string) ([]meme.Meme, error)
}

func New(cfg config.Config, client *http.Client, posted store.Checker, log *slog.Logger) (MemeSource, error) {
	switch cfg.MemeSource {
	case config.MemeSource9GAG:
		return &nineGAGSource{
			client:    client,
			userAgent: cfg.RedditUserAgent,
			feedType:  cfg.NineGAGType,
			postLimit: cfg.PostLimit,
			retryMax:  cfg.RetryMax,
			posted:    posted,
			log:       log,
		}, nil
	case config.MemeSourceReddit:
	default:
		return nil, fmt.Errorf("unsupported meme source %q", cfg.MemeSource)
	}

	base := redditBase{
		client:    client,
		userAgent: cfg.RedditUserAgent,
		topPeriod: cfg.TopPeriod,
		postLimit: cfg.PostLimit,
		retryMax:  cfg.RetryMax,
		allowNSFW: cfg.AllowNSFW,
		posted:    posted,
		log:       log,
	}

	switch cfg.RedditMode {
	case config.RedditModePublic:
		return &redditPublicSource{redditBase: base}, nil
	case config.RedditModeOAuth:
		return &redditOAuthSource{
			redditBase:   base,
			clientID:     cfg.RedditClientID,
			clientSecret: cfg.RedditClientSecret,
			username:     cfg.RedditUsername,
			password:     cfg.RedditPassword,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported reddit mode %q", cfg.RedditMode)
	}
}
