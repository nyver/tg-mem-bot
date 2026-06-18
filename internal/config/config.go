package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type RedditMode string

const (
	RedditModePublic RedditMode = "public"
	RedditModeOAuth  RedditMode = "oauth"
)

type MemeSource string

const (
	MemeSourceReddit MemeSource = "reddit"
	MemeSource9GAG   MemeSource = "9gag"
)

type Config struct {
	TelegramBotToken  string `yaml:"telegram_bot_token"`
	TelegramChannelID string `yaml:"telegram_channel_id"`

	MemeSource MemeSource `yaml:"meme_source"`

	RedditMode         RedditMode `yaml:"reddit_mode"`
	RedditUserAgent    string     `yaml:"reddit_user_agent"`
	RedditClientID     string     `yaml:"reddit_client_id"`
	RedditClientSecret string     `yaml:"reddit_client_secret"`
	RedditUsername     string     `yaml:"reddit_username"`
	RedditPassword     string     `yaml:"reddit_password"`

	Subreddits  []string      `yaml:"reddit_subreddits"`
	NineGAGType string        `yaml:"ninegag_type"`
	TopPeriod   string        `yaml:"top_period"`
	PostLimit   int           `yaml:"post_limit"`
	PostCron    string        `yaml:"post_cron"`
	Timezone    string        `yaml:"timezone"`
	DBPath      string        `yaml:"db_path"`
	MaxMediaMB  int64         `yaml:"max_media_mb"`
	AllowNSFW   bool          `yaml:"allow_nsfw"`
	HTTPTimeout time.Duration `yaml:"http_timeout"`
	RetryMax    int           `yaml:"retry_max"`

	PublishOnStartup          bool `yaml:"publish_on_startup"`
	HousekeepingRetentionDays int  `yaml:"housekeeping_retention_days"`
}

func Load() (Config, error) {
	return LoadFile(configPath())
}

func LoadFile(path string) (Config, error) {
	raw := defaultFile()
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	cfg, err := raw.config()
	if err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}

	return cfg, cfg.Validate()
}

type fileConfig struct {
	Telegram telegramConfig `yaml:"telegram"`
	Provider providerConfig `yaml:"provider"`
	Reddit   redditConfig   `yaml:"reddit"`
	NineGAG  nineGAGConfig  `yaml:"ninegag"`
	Posting  postingConfig  `yaml:"posting"`
	Storage  storageConfig  `yaml:"storage"`
	HTTP     httpConfig     `yaml:"http"`

	TelegramBotToken  string `yaml:"telegram_bot_token"`
	TelegramChannelID string `yaml:"telegram_channel_id"`

	MemeSource MemeSource `yaml:"meme_source"`

	RedditMode         RedditMode `yaml:"reddit_mode"`
	RedditUserAgent    string     `yaml:"reddit_user_agent"`
	RedditClientID     string     `yaml:"reddit_client_id"`
	RedditClientSecret string     `yaml:"reddit_client_secret"`
	RedditUsername     string     `yaml:"reddit_username"`
	RedditPassword     string     `yaml:"reddit_password"`

	RedditSubreddits []string `yaml:"reddit_subreddits"`
	Subreddits       []string `yaml:"subreddits"`
	NineGAGType      string   `yaml:"ninegag_type"`
	TopPeriod        string   `yaml:"top_period"`
	PostLimit        int      `yaml:"post_limit"`
	PostCron         string   `yaml:"post_cron"`
	Timezone         string   `yaml:"timezone"`
	DBPath           string   `yaml:"db_path"`
	MaxMediaMB       int64    `yaml:"max_media_mb"`
	AllowNSFW        bool     `yaml:"allow_nsfw"`
	HTTPTimeout      string   `yaml:"http_timeout"`
	RetryMax         int      `yaml:"retry_max"`

	PublishOnStartup          bool `yaml:"publish_on_startup"`
	HousekeepingRetentionDays int  `yaml:"housekeeping_retention_days"`
}

type telegramConfig struct {
	BotToken  string `yaml:"bot_token"`
	ChannelID string `yaml:"channel_id"`
}

type providerConfig struct {
	Source MemeSource `yaml:"source"`
}

type redditConfig struct {
	Mode         RedditMode `yaml:"mode"`
	UserAgent    string     `yaml:"user_agent"`
	ClientID     string     `yaml:"client_id"`
	ClientSecret string     `yaml:"client_secret"`
	Username     string     `yaml:"username"`
	Password     string     `yaml:"password"`
	Subreddits   []string   `yaml:"subreddits"`
	TopPeriod    string     `yaml:"top_period"`
	AllowNSFW    bool       `yaml:"allow_nsfw"`
}

type nineGAGConfig struct {
	Type string `yaml:"type"`
}

type postingConfig struct {
	Limit            int    `yaml:"limit"`
	Cron             string `yaml:"cron"`
	Timezone         string `yaml:"timezone"`
	MaxMediaMB       int64  `yaml:"max_media_mb"`
	PublishOnStartup bool   `yaml:"publish_on_startup"`
}

type storageConfig struct {
	DBPath                    string `yaml:"db_path"`
	HousekeepingRetentionDays int    `yaml:"housekeeping_retention_days"`
}

type httpConfig struct {
	Timeout  string `yaml:"timeout"`
	RetryMax int    `yaml:"retry_max"`
}

func defaultFile() fileConfig {
	cfg := defaults()
	return fileConfig{
		TelegramBotToken:          cfg.TelegramBotToken,
		TelegramChannelID:         cfg.TelegramChannelID,
		MemeSource:                cfg.MemeSource,
		RedditMode:                cfg.RedditMode,
		RedditUserAgent:           cfg.RedditUserAgent,
		RedditClientID:            cfg.RedditClientID,
		RedditClientSecret:        cfg.RedditClientSecret,
		RedditUsername:            cfg.RedditUsername,
		RedditPassword:            cfg.RedditPassword,
		RedditSubreddits:          nil,
		NineGAGType:               cfg.NineGAGType,
		TopPeriod:                 cfg.TopPeriod,
		PostLimit:                 cfg.PostLimit,
		PostCron:                  cfg.PostCron,
		Timezone:                  cfg.Timezone,
		DBPath:                    cfg.DBPath,
		MaxMediaMB:                cfg.MaxMediaMB,
		AllowNSFW:                 cfg.AllowNSFW,
		HTTPTimeout:               cfg.HTTPTimeout.String(),
		RetryMax:                  cfg.RetryMax,
		PublishOnStartup:          cfg.PublishOnStartup,
		HousekeepingRetentionDays: cfg.HousekeepingRetentionDays,
	}
}

func (f fileConfig) config() (Config, error) {
	timeoutValue := coalesceString(f.HTTP.Timeout, f.HTTPTimeout)
	timeout, err := time.ParseDuration(strings.TrimSpace(timeoutValue))
	if err != nil {
		return Config{}, fmt.Errorf("http_timeout is invalid: %w", err)
	}
	subreddits := firstNonEmpty(f.Reddit.Subreddits, firstNonEmpty(f.RedditSubreddits, f.Subreddits))
	if len(subreddits) == 0 {
		subreddits = defaults().Subreddits
	}
	return Config{
		TelegramBotToken:          coalesceString(f.Telegram.BotToken, f.TelegramBotToken),
		TelegramChannelID:         coalesceString(f.Telegram.ChannelID, f.TelegramChannelID),
		MemeSource:                coalesceMemeSource(f.Provider.Source, f.MemeSource),
		RedditMode:                coalesceRedditMode(f.Reddit.Mode, f.RedditMode),
		RedditUserAgent:           coalesceString(f.Reddit.UserAgent, f.RedditUserAgent),
		RedditClientID:            coalesceString(f.Reddit.ClientID, f.RedditClientID),
		RedditClientSecret:        coalesceString(f.Reddit.ClientSecret, f.RedditClientSecret),
		RedditUsername:            coalesceString(f.Reddit.Username, f.RedditUsername),
		RedditPassword:            coalesceString(f.Reddit.Password, f.RedditPassword),
		Subreddits:                normalizeSubreddits(subreddits),
		NineGAGType:               strings.TrimSpace(coalesceString(f.NineGAG.Type, f.NineGAGType)),
		TopPeriod:                 coalesceString(f.Reddit.TopPeriod, f.TopPeriod),
		PostLimit:                 coalesceInt(f.Posting.Limit, f.PostLimit),
		PostCron:                  coalesceString(f.Posting.Cron, f.PostCron),
		Timezone:                  coalesceString(f.Posting.Timezone, f.Timezone),
		DBPath:                    coalesceString(f.Storage.DBPath, f.DBPath),
		MaxMediaMB:                coalesceInt64(f.Posting.MaxMediaMB, f.MaxMediaMB),
		AllowNSFW:                 f.Reddit.AllowNSFW || f.AllowNSFW,
		HTTPTimeout:               timeout,
		RetryMax:                  coalesceInt(f.HTTP.RetryMax, f.RetryMax),
		PublishOnStartup:          f.Posting.PublishOnStartup || f.PublishOnStartup,
		HousekeepingRetentionDays: coalesceInt(f.Storage.HousekeepingRetentionDays, f.HousekeepingRetentionDays),
	}, nil
}

func defaults() Config {
	return Config{
		MemeSource:                MemeSourceReddit,
		RedditMode:                RedditModePublic,
		Subreddits:                []string{"memes", "dankmemes", "meirl"},
		NineGAGType:               "hot",
		TopPeriod:                 "day",
		PostLimit:                 25,
		PostCron:                  "0 9 * * *",
		Timezone:                  "UTC",
		DBPath:                    "/data/bot.db",
		MaxMediaMB:                10,
		AllowNSFW:                 false,
		HTTPTimeout:               30 * time.Second,
		RetryMax:                  4,
		PublishOnStartup:          false,
		HousekeepingRetentionDays: 7,
	}
}

func configPath() string {
	if value := strings.TrimSpace(os.Getenv("CONFIG_PATH")); value != "" {
		return value
	}
	return "configs/config.yaml"
}

func normalizeSubreddits(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(strings.TrimPrefix(value, "r/"))
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func firstNonEmpty(primary, fallback []string) []string {
	if len(primary) > 0 {
		return primary
	}
	return fallback
}

func coalesceString(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return primary
	}
	return fallback
}

func coalesceInt(primary, fallback int) int {
	if primary != 0 {
		return primary
	}
	return fallback
}

func coalesceInt64(primary, fallback int64) int64 {
	if primary != 0 {
		return primary
	}
	return fallback
}

func coalesceMemeSource(primary, fallback MemeSource) MemeSource {
	if primary != "" {
		return primary
	}
	return fallback
}

func coalesceRedditMode(primary, fallback RedditMode) RedditMode {
	if primary != "" {
		return primary
	}
	return fallback
}

func (c Config) Validate() error {
	var problems []string
	required := map[string]string{
		"TELEGRAM_BOT_TOKEN":  c.TelegramBotToken,
		"TELEGRAM_CHANNEL_ID": c.TelegramChannelID,
	}
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			problems = append(problems, name+" is required")
		}
	}

	switch c.MemeSource {
	case MemeSourceReddit:
		if strings.TrimSpace(c.RedditUserAgent) == "" {
			problems = append(problems, "REDDIT_USER_AGENT is required when meme_source=reddit")
		}
		switch c.RedditMode {
		case RedditModePublic:
		case RedditModeOAuth:
			oauthRequired := map[string]string{
				"REDDIT_CLIENT_ID":     c.RedditClientID,
				"REDDIT_CLIENT_SECRET": c.RedditClientSecret,
				"REDDIT_USERNAME":      c.RedditUsername,
				"REDDIT_PASSWORD":      c.RedditPassword,
			}
			for name, value := range oauthRequired {
				if strings.TrimSpace(value) == "" {
					problems = append(problems, name+" is required when REDDIT_MODE=oauth")
				}
			}
		default:
			problems = append(problems, "REDDIT_MODE must be public or oauth")
		}
	case MemeSource9GAG:
		switch c.NineGAGType {
		case "hot", "trending", "fresh":
		default:
			problems = append(problems, "NINEGAG_TYPE must be hot, trending, or fresh")
		}
	default:
		problems = append(problems, "MEME_SOURCE must be reddit or 9gag")
	}

	if c.MemeSource == MemeSourceReddit && len(c.Subreddits) == 0 {
		problems = append(problems, "SUBREDDITS must contain at least one subreddit")
	}
	if c.PostLimit <= 0 {
		problems = append(problems, "POST_LIMIT must be positive")
	}
	if c.MaxMediaMB <= 0 {
		problems = append(problems, "MAX_MEDIA_MB must be positive")
	}
	if c.RetryMax < 0 {
		problems = append(problems, "RETRY_MAX must not be negative")
	}
	if c.HousekeepingRetentionDays < 0 {
		problems = append(problems, "HOUSEKEEPING_RETENTION_DAYS must not be negative")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		problems = append(problems, fmt.Sprintf("TIMEZONE is invalid: %v", err))
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
