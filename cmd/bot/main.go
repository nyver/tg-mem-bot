package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"

	"memtgbot/internal/app"
	"memtgbot/internal/config"
	"memtgbot/internal/publisher"
	"memtgbot/internal/source"
	"memtgbot/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log); err != nil {
		log.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: cfg.HTTPTimeout}
	application, tg, st, err := buildApp(ctx, cfg, client, log)
	if err != nil {
		return err
	}
	defer st.Close()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "publish-now", "once":
			if err := runHousekeeping(ctx, cfg, st, log); err != nil {
				return err
			}
			_, err := application.RunOnce(ctx)
			return err
		case "serve":
		default:
			return errors.New("unknown command; use serve, publish-now, or once")
		}
	}

	return serve(ctx, cfg, loc, application, tg, st, log)
}

func buildApp(ctx context.Context, cfg config.Config, client *http.Client, log *slog.Logger) (*app.App, *publisher.Telegram, store.Store, error) {
	st, err := store.OpenSQLite(ctx, cfg.DBPath)
	if err != nil {
		return nil, nil, nil, err
	}

	src, err := source.New(cfg, client, st, log)
	if err != nil {
		_ = st.Close()
		return nil, nil, nil, err
	}
	tg := publisher.NewTelegram(client, cfg.TelegramBotToken, cfg.TelegramChannelID, cfg.RetryMax)
	application := app.New(cfg, client, src, tg, st, log)
	return application, tg, st, nil
}

func serve(ctx context.Context, cfg config.Config, loc *time.Location, application *app.App, tg *publisher.Telegram, st store.Store, log *slog.Logger) error {
	c := cron.New(
		cron.WithLocation(loc),
		cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger)),
	)
	if _, err := c.AddFunc(cfg.PostCron, func() {
		// Derive from the signal context so the job is cancelled on shutdown.
		cycleCtx, cancel := context.WithTimeout(ctx, cfg.HTTPTimeout*time.Duration(cfg.RetryMax+3))
		defer cancel()
		if err := runHousekeeping(cycleCtx, cfg, st, log); err != nil {
			log.Error("housekeeping failed", "error", err)
		}
		if _, err := application.RunOnce(cycleCtx); err != nil {
			log.Error("publication cycle failed", "error", err)
		}
	}); err != nil {
		return err
	}

	if err := runHousekeeping(ctx, cfg, st, log); err != nil {
		return err
	}
	postedToday, err := st.PostedToday(ctx, loc)
	if err != nil {
		return err
	}
	if !cfg.PublishOnStartup {
		log.Info("startup publication skipped; disabled by config")
	} else if postedToday {
		log.Info("startup publication skipped; already posted today")
	} else {
		log.Info("startup publication attempt")
		// Scoped closure ensures cancel() is deferred and panic-safe.
		func() {
			startupCtx, cancel := context.WithTimeout(ctx, publicationTimeout(cfg))
			defer cancel()
			if _, err := application.RunOnce(startupCtx); err != nil {
				log.Error("startup publication failed", "error", err)
			}
		}()
	}

	c.Start()

	// Track the command listener goroutine so shutdown can wait for it.
	var cmdWg sync.WaitGroup
	cmdWg.Add(1)
	go func() {
		defer cmdWg.Done()
		tg.ListenCommands(ctx, log, func(ctx context.Context) (bool, error) {
			log.Info("manual publication requested")
			commandCtx, cancel := context.WithTimeout(ctx, newCommandTimeout(cfg))
			defer cancel()

			if err := runHousekeeping(commandCtx, cfg, st, log); err != nil {
				log.Error("manual publication housekeeping failed", "error", err)
				return false, err
			}
			published, err := application.TryRunOnce(commandCtx)
			if err != nil {
				log.Error("manual publication failed", "error", err)
				return false, err
			}
			log.Info("manual publication finished", "published", published)
			return published, nil
		})
	}()

	log.Info("scheduler started", "cron", cfg.PostCron, "timezone", cfg.Timezone, "reddit_mode", cfg.RedditMode)
	log.Info("telegram command listener started")
	<-ctx.Done()
	log.Info("shutdown signal received")
	shutdownCtx := c.Stop()
	<-shutdownCtx.Done()
	cmdWg.Wait()
	return nil
}

func publicationTimeout(cfg config.Config) time.Duration {
	timeout := cfg.HTTPTimeout * 2
	if timeout < 30*time.Second {
		return 30 * time.Second
	}
	if timeout > 90*time.Second {
		return 90 * time.Second
	}
	return timeout
}

func newCommandTimeout(cfg config.Config) time.Duration {
	timeout := cfg.HTTPTimeout * 2
	if timeout < 15*time.Second {
		return 15 * time.Second
	}
	if timeout > 60*time.Second {
		return 60 * time.Second
	}
	return timeout
}

func runHousekeeping(ctx context.Context, cfg config.Config, st store.Store, log *slog.Logger) error {
	if cfg.HousekeepingRetentionDays == 0 {
		log.Debug("housekeeping skipped; retention is disabled")
		return nil
	}
	cutoff := time.Now().Add(-time.Duration(cfg.HousekeepingRetentionDays) * 24 * time.Hour)
	deleted, err := st.DeletePostedBefore(ctx, cutoff)
	if err != nil {
		return err
	}
	if deleted > 0 {
		log.Info("housekeeping deleted old posted records", "deleted", deleted, "retention_days", cfg.HousekeepingRetentionDays)
	}
	return nil
}
