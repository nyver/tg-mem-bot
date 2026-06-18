package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadFileParsesYAMLConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte(`
telegram:
  bot_token: token
  channel_id: "@channel"
provider:
  source: reddit
reddit:
  mode: public
  user_agent: telegram-meme-bot/1.0 by u/name
  subreddits:
    - r/memes
  top_period: day
  allow_nsfw: false
ninegag:
  type: hot
posting:
  limit: 10
  cron: "0 9 * * *"
  timezone: UTC
  max_media_mb: 10
  publish_on_startup: true
storage:
  db_path: ./bot.db
  housekeeping_retention_days: 3
http:
  timeout: 30s
  retry_max: 2
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPTimeout != 30*time.Second {
		t.Fatalf("HTTPTimeout = %s, want 30s", cfg.HTTPTimeout)
	}
	if len(cfg.Subreddits) != 1 || cfg.Subreddits[0] != "memes" {
		t.Fatalf("Subreddits = %#v, want [memes]", cfg.Subreddits)
	}
	if cfg.HousekeepingRetentionDays != 3 {
		t.Fatalf("HousekeepingRetentionDays = %d, want 3", cfg.HousekeepingRetentionDays)
	}
	if !cfg.PublishOnStartup {
		t.Fatal("PublishOnStartup = false, want true")
	}
}

func TestLoadFileParses9GAGConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte(`
telegram:
  bot_token: token
  channel_id: "@channel"
provider:
  source: 9gag
ninegag:
  type: trending
posting:
  limit: 10
  cron: "0 9 * * *"
  timezone: UTC
  max_media_mb: 10
storage:
  db_path: ./bot.db
http:
  timeout: 30s
  retry_max: 2
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MemeSource != MemeSource9GAG {
		t.Fatalf("MemeSource = %q, want 9gag", cfg.MemeSource)
	}
	if cfg.NineGAGType != "trending" {
		t.Fatalf("NineGAGType = %q, want trending", cfg.NineGAGType)
	}
}

func TestLoadFileSupportsDeprecatedSubredditsKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte(`
telegram_bot_token: token
telegram_channel_id: "@channel"
meme_source: reddit
reddit_mode: public
reddit_user_agent: telegram-meme-bot/1.0 by u/name
subreddits:
  - r/memes
post_limit: 10
post_cron: "0 9 * * *"
timezone: UTC
db_path: ./bot.db
max_media_mb: 10
http_timeout: 30s
retry_max: 2
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Subreddits) != 1 || cfg.Subreddits[0] != "memes" {
		t.Fatalf("Subreddits = %#v, want [memes]", cfg.Subreddits)
	}
}
