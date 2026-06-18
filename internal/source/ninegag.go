package source

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"memtgbot/internal/httpx"
	"memtgbot/internal/meme"
	"memtgbot/internal/store"
)

type nineGAGSource struct {
	client    *http.Client
	userAgent string
	feedType  string
	postLimit int
	retryMax  int
	posted    store.Checker
	log       *slog.Logger
}

type nineGAGResponse struct {
	Data struct {
		Posts []nineGAGPost `json:"posts"`
	} `json:"data"`
}

type nineGAGPost struct {
	ID     string                  `json:"id"`
	Title  string                  `json:"title"`
	URL    string                  `json:"url"`
	Images map[string]nineGAGImage `json:"images"`
}

type nineGAGImage struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func (s *nineGAGSource) Top(ctx context.Context, _ []string) ([]meme.Meme, error) {
	endpoint := fmt.Sprintf("https://9gag.com/v1/group-posts/group/default/type/%s", s.feedType)
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	q := parsed.Query()
	q.Set("c", fmt.Sprintf("%d", s.postLimit))
	parsed.RawQuery = q.Encode()

	resp, err := httpx.Do(ctx, s.client, s.retryMax, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", s.userAgent)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.Header.Set("Referer", "https://9gag.com/")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("9gag returned %d from %s: %s", resp.StatusCode, parsed.Host, summarizeBody(body))
	}

	var body nineGAGResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode 9gag response: %w", err)
	}
	return s.filter(ctx, body.Data.Posts)
}

func (s *nineGAGSource) filter(ctx context.Context, posts []nineGAGPost) ([]meme.Meme, error) {
	out := make([]meme.Meme, 0, len(posts))
	for i, post := range posts {
		m, reason := nineGAGPostToMeme(post, len(posts)-i)
		if reason != "" {
			s.log.Debug("skip 9gag post", "id", post.ID, "reason", reason)
			continue
		}
		already, err := s.posted.AlreadyPosted(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		if already {
			s.log.Debug("skip 9gag post", "id", m.ID, "reason", "already_posted")
			continue
		}
		out = append(out, m)
	}
	sortMemes(out)
	return out, nil
}

func nineGAGPostToMeme(post nineGAGPost, score int) (meme.Meme, string) {
	if strings.TrimSpace(post.ID) == "" {
		return meme.Meme{}, "missing_id"
	}
	mediaURL, kind, ok := nineGAGMedia(post.Images)
	if !ok {
		return meme.Meme{}, "unsupported_media"
	}
	return meme.Meme{
		ID:        "9gag_" + post.ID,
		Title:     strings.TrimSpace(post.Title),
		Subreddit: "9GAG",
		Permalink: nineGAGPermalink(post),
		MediaURL:  mediaURL,
		Kind:      kind,
		Score:     score,
	}, ""
}

func nineGAGMedia(images map[string]nineGAGImage) (string, meme.MediaKind, bool) {
	for _, key := range []string{"image700", "image460", "image460sv", "image460svwm"} {
		img, ok := images[key]
		if !ok || img.URL == "" {
			continue
		}
		kind, mediaURL, ok := mediaKind(img.URL, "")
		if ok {
			return mediaURL, kind, true
		}
	}
	return "", "", false
}

func nineGAGPermalink(post nineGAGPost) string {
	if strings.HasPrefix(post.URL, "http://") || strings.HasPrefix(post.URL, "https://") {
		return post.URL
	}
	if post.URL != "" {
		return "https://9gag.com" + post.URL
	}
	return "https://9gag.com/gag/" + post.ID
}
