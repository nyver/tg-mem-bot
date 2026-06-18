# Telegram Meme Bot

Long-running Go bot that posts the top daily Reddit meme to a Telegram channel.

## Features

- Reddit `public` mode via `.json` endpoints.
- Reddit `oauth` mode for script apps.
- Telegram multipart upload through `sendPhoto` or `sendAnimation`.
- SQLite deduplication with `modernc.org/sqlite`.
- Internal cron scheduler with graceful shutdown.
- Docker Compose deployment with persistent `/data`.

## Configuration

Copy `configs/config.example.yaml` to `configs/config.yaml` and fill in:

```bash
cp configs/config.example.yaml configs/config.yaml
```

Required values:

- `telegram.bot_token`: token from BotFather.
- `telegram.channel_id`: numeric chat ID or `@channel_username`.
- `provider.source`: `reddit` or `9gag`.
- `reddit.user_agent`: descriptive user agent, for example `telegram-meme-bot/1.0 by u/name`. Required for `provider.source: reddit`.

For 9GAG, set:

```yaml
provider:
  source: 9gag
ninegag:
  type: hot # hot, trending, or fresh
```

For Reddit, configure subreddit list separately:

```yaml
provider:
  source: reddit
reddit:
  subreddits:
    - memes
    - dankmemes
    - meirl
```

For `reddit_mode: oauth`, also fill:

- `reddit_client_id`
- `reddit_client_secret`
- `reddit_username`
- `reddit_password`

## Run Locally

```bash
go mod tidy
go test ./...
go run ./cmd/bot
```

For local runs, set `db_path: ./bot.db` unless `/data` exists. You can use `CONFIG_PATH=/path/to/config.yaml` to load a non-default config path.

To build a Windows executable into the project root:

```powershell
.\scripts\build-windows.bat
```

The output is `.\memebot.exe`.

To force a single publication attempt without starting the scheduler:

```bash
go run ./cmd/bot publish-now
```

The shorter alias `once` does the same thing.

When running normally, the bot also answers Telegram commands:

- `/start`
- `/help`
- `/new` - publish a new meme now

## Docker

```bash
docker compose up -d --build
docker compose logs -f
```

The `memebot-data` volume stores SQLite data, so container restarts do not repost the same meme.

To force one publication attempt in Docker:

```bash
docker compose run --rm memebot publish-now
```

## Notes

- Set `posting.publish_on_startup: true` if you want the bot to try posting immediately after launch; by default startup posting is disabled so commands become available right away.
- `posting.cron` uses standard five-field cron syntax, for example `0 9 * * *`.
- `storage.housekeeping_retention_days` deletes old posted IDs from SQLite; the default is `7`, and `0` disables cleanup.
- Reddit can block anonymous `public` access with `403`; for stable production use, set `reddit.mode: oauth` and fill Reddit script-app credentials.
- `reddit.subreddits` is used only by Reddit. 9GAG ignores it and uses `ninegag.type`.
- 9GAG uses the public `9gag.com/v1` feed and may also be rate-limited by 9GAG.
- Videos and galleries are skipped. Static images and `.gif` / `.gifv` animations are supported.
- Media is downloaded first and uploaded to Telegram as multipart data instead of passing a URL to Telegram.
