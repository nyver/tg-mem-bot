package publisher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"memtgbot/internal/httpx"
	"memtgbot/internal/meme"
)

type Telegram struct {
	client    *http.Client
	token     string
	channelID string
	retryMax  int
}

func NewTelegram(client *http.Client, token, channelID string, retryMax int) *Telegram {
	return &Telegram{
		client:    client,
		token:     token,
		channelID: channelID,
		retryMax:  retryMax,
	}
}

func (t *Telegram) Publish(ctx context.Context, m meme.Meme, items []MediaItem) error {
	if len(items) == 0 {
		return errors.New("publish called with no media items")
	}
	if len(items) > 1 {
		return t.sendMediaGroup(ctx, m, items)
	}
	item := items[0]
	switch item.Kind {
	case meme.MediaKindPhoto:
		return t.sendSingleMedia(ctx, m, "sendPhoto", "photo", "meme.jpg", item.Data)
	case meme.MediaKindAnimation:
		return t.sendSingleMedia(ctx, m, "sendAnimation", "animation", "meme.mp4", item.Data)
	case meme.MediaKindVideo:
		return t.sendSingleMedia(ctx, m, "sendVideo", "video", "meme.mp4", item.Data)
	default:
		return fmt.Errorf("unsupported media kind %q", item.Kind)
	}
}

func (t *Telegram) sendSingleMedia(ctx context.Context, m meme.Meme, endpoint, field, filename string, data []byte) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("chat_id", t.channelID); err != nil {
		return err
	}
	if err := w.WriteField("caption", caption(m)); err != nil {
		return err
	}
	if err := w.WriteField("parse_mode", "HTML"); err != nil {
		return err
	}
	part, err := w.CreateFormFile(field, filename)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return t.postMultipart(ctx, endpoint, body.Bytes(), w.FormDataContentType())
}

func (t *Telegram) sendMediaGroup(ctx context.Context, m meme.Meme, items []MediaItem) error {
	type inputMedia struct {
		Type      string `json:"type"`
		Media     string `json:"media"`
		Caption   string `json:"caption,omitempty"`
		ParseMode string `json:"parse_mode,omitempty"`
	}

	mediaArr := make([]inputMedia, len(items))
	for i, item := range items {
		mediaType := "photo"
		if item.Kind == meme.MediaKindVideo {
			mediaType = "video"
		}
		im := inputMedia{
			Type:  mediaType,
			Media: fmt.Sprintf("attach://file%d", i),
		}
		if i == 0 {
			im.Caption = caption(m)
			im.ParseMode = "HTML"
		}
		mediaArr[i] = im
	}

	mediaJSON, err := json.Marshal(mediaArr)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("chat_id", t.channelID); err != nil {
		return err
	}
	if err := w.WriteField("media", string(mediaJSON)); err != nil {
		return err
	}
	for i, item := range items {
		ext := "jpg"
		if item.Kind == meme.MediaKindVideo {
			ext = "mp4"
		}
		part, err := w.CreateFormFile(fmt.Sprintf("file%d", i), fmt.Sprintf("media%d.%s", i, ext))
		if err != nil {
			return err
		}
		if _, err := part.Write(item.Data); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return t.postMultipart(ctx, "sendMediaGroup", body.Bytes(), w.FormDataContentType())
}

func (t *Telegram) postMultipart(ctx context.Context, endpoint string, snapshot []byte, contentType string) error {
	apiURL := fmt.Sprintf("https://api.telegram.org/bot%s/%s", t.token, endpoint)
	resp, err := httpx.Do(ctx, t.client, t.retryMax, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(snapshot))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", contentType)
		return req, nil
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return checkTelegramResponse(resp)
}

func checkTelegramResponse(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	var tgErr telegramError
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&tgErr)
	if tgErr.Parameters.RetryAfter > 0 {
		return fmt.Errorf("telegram rate limited; retry_after=%s", (time.Duration(tgErr.Parameters.RetryAfter) * time.Second).String())
	}
	if tgErr.Description != "" {
		return fmt.Errorf("telegram returned %d: %s", resp.StatusCode, tgErr.Description)
	}
	return fmt.Errorf("telegram returned %d", resp.StatusCode)
}

type telegramError struct {
	Description string `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

type telegramUpdatesResponse struct {
	OK     bool             `json:"ok"`
	Result []telegramUpdate `json:"result"`
}

type telegramUpdate struct {
	UpdateID int             `json:"update_id"`
	Message  telegramMessage `json:"message"`
}

type telegramMessage struct {
	MessageID int          `json:"message_id"`
	Text      string       `json:"text"`
	Chat      telegramChat `json:"chat"`
}

type telegramChat struct {
	ID int64 `json:"id"`
}

type NewMemeHandler func(ctx context.Context) (bool, error)

func (t *Telegram) ListenCommands(ctx context.Context, log *slog.Logger, handleNew NewMemeHandler) {
	var offset int
	for {
		if err := ctx.Err(); err != nil {
			return
		}
		updates, err := t.getUpdates(ctx, offset)
		if err != nil {
			log.Warn("telegram command polling failed", "error", err)
			timer := time.NewTimer(5 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		for _, update := range updates {
			offset = update.UpdateID + 1
			if update.Message.Chat.ID == 0 {
				continue
			}
			command, ok := parseCommand(update.Message.Text)
			if !ok {
				continue
			}
			reply := t.handleCommand(ctx, log, update.Message.Chat.ID, command, handleNew)
			if reply == "" {
				continue
			}
			if err := t.sendMessage(ctx, update.Message.Chat.ID, reply); err != nil {
				log.Warn("telegram command reply failed", "chat_id", update.Message.Chat.ID, "error", err)
			}
		}
	}
}

func (t *Telegram) handleCommand(ctx context.Context, log *slog.Logger, chatID int64, command string, handleNew NewMemeHandler) string {
	switch command {
	case "/start":
		return "Hi! I publish the top Reddit meme to the configured Telegram channel. Use /help to see commands."
	case "/help":
		return "Commands:\n/start - about this bot\n/help - command list\n/new - publish a new meme now"
	case "/new":
		if handleNew == nil {
			return "The /new command is not available in this mode."
		}
		if err := t.sendMessage(ctx, chatID, "Looking for a fresh meme..."); err != nil {
			log.Warn("telegram command progress reply failed", "chat_id", chatID, "error", err)
		}
		published, err := handleNew(ctx)
		if err != nil {
			log.Warn("telegram /new command failed", "chat_id", chatID, "error", err)
			return userFacingError(err)
		}
		if !published {
			return "No suitable new meme found right now."
		}
		return "Done. A new meme was published to the configured channel."
	default:
		return ""
	}
}

func userFacingError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "The request timed out while looking for a meme. Try again later, or switch Reddit to oauth mode."
	}
	msg := err.Error()
	if strings.Contains(msg, "publication is already running") {
		return "A publication attempt is already running. Please try again in a minute."
	}
	if strings.Contains(msg, "fetch public reddit failed") || strings.Contains(msg, "reddit returned 403") {
		return "Reddit blocked public access. Set reddit_mode: oauth in configs/config.yaml, or try a real reddit_user_agent."
	}
	return "Could not publish a new meme: " + msg
}

func (t *Telegram) getUpdates(ctx context.Context, offset int) ([]telegramUpdate, error) {
	values := url.Values{}
	values.Set("timeout", "25")
	values.Set("allowed_updates", `["message"]`)
	if offset > 0 {
		values.Set("offset", strconv.Itoa(offset))
	}
	apiURL := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?%s", t.token, values.Encode())
	resp, err := httpx.Do(ctx, t.client, t.retryMax, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("telegram getUpdates returned %d", resp.StatusCode)
	}
	var body telegramUpdatesResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	if !body.OK {
		return nil, fmt.Errorf("telegram getUpdates response is not ok")
	}
	return body.Result, nil
}

func (t *Telegram) sendMessage(ctx context.Context, chatID int64, text string) error {
	form := url.Values{}
	form.Set("chat_id", strconv.FormatInt(chatID, 10))
	form.Set("text", text)

	apiURL := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", t.token)
	resp, err := httpx.Do(ctx, t.client, t.retryMax, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return req, nil
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("telegram sendMessage returned %d", resp.StatusCode)
	}
	return nil
}

func parseCommand(text string) (string, bool) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return "", false
	}
	command := strings.ToLower(strings.TrimSpace(fields[0]))
	if at := strings.Index(command, "@"); at >= 0 {
		command = command[:at]
	}
	return command, command == "/start" || command == "/help" || command == "/new"
}

func DownloadMedia(ctx context.Context, client *http.Client, mediaURL string, maxBytes int64, retryMax int, userAgent string) ([]byte, error) {
	resp, err := httpx.Do(ctx, client, retryMax, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
		if err != nil {
			return nil, err
		}
		if userAgent != "" {
			req.Header.Set("User-Agent", userAgent)
		}
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("media download returned %d", resp.StatusCode)
	}
	if contentLength := resp.Header.Get("Content-Length"); contentLength != "" {
		if size, err := strconv.ParseInt(contentLength, 10, 64); err == nil && size > maxBytes {
			return nil, fmt.Errorf("media too large: %d bytes > %d bytes", size, maxBytes)
		}
	}
	limited := io.LimitReader(resp.Body, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("media too large: exceeds %d bytes", maxBytes)
	}
	return data, nil
}

func caption(m meme.Meme) string {
	title := strings.TrimSpace(m.Title)
	if title == "" {
		title = "Meme"
	}
	sourceLabel, linkLabel := "r/"+m.Subreddit, "Original on Reddit"
	if m.Subreddit == "9GAG" {
		sourceLabel, linkLabel = "9GAG", "Original on 9GAG"
	}
	return fmt.Sprintf("<b>%s</b>\n%s\n<a href=\"%s\">%s</a>",
		html.EscapeString(title),
		html.EscapeString(sourceLabel),
		html.EscapeString(m.Permalink),
		html.EscapeString(linkLabel),
	)
}
