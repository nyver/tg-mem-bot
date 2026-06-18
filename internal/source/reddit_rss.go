package source

import (
	"context"
	"encoding/xml"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"memtgbot/internal/httpx"
	"memtgbot/internal/meme"
)

var (
	rssURLRe       = regexp.MustCompile(`https?://[^\s"'<>]+`)
	redditPostIDRe = regexp.MustCompile(`/comments/([^/]+)/`)
)

type redditRSS struct {
	Channel struct {
		Items []redditRSSItem `xml:"item"`
	} `xml:"channel"`
}

type redditRSSItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
}

func (b redditBase) fetchTopRSS(ctx context.Context, endpoint string, subreddit string) ([]meme.Meme, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	q := parsed.Query()
	q.Set("t", b.topPeriod)
	q.Set("limit", fmt.Sprintf("%d", b.postLimit))
	parsed.RawQuery = q.Encode()

	resp, err := httpx.Do(ctx, b.client, b.retryMax, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", b.userAgent)
		req.Header.Set("Accept", "application/rss+xml, application/xml;q=0.9, text/xml;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("reddit rss returned %d from %s: %s", resp.StatusCode, parsed.Host, summarizeBody(body))
	}

	var feed redditRSS
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, fmt.Errorf("decode reddit rss: %w", err)
	}
	return b.rssItemsToMemes(ctx, feed.Channel.Items, subreddit)
}

func (b redditBase) rssItemsToMemes(ctx context.Context, items []redditRSSItem, subreddit string) ([]meme.Meme, error) {
	out := make([]meme.Meme, 0, len(items))
	for i, item := range items {
		m, reason := rssItemToMeme(item, subreddit, len(items)-i)
		if reason != "" {
			b.log.Debug("skip reddit rss item", "link", item.Link, "reason", reason)
			continue
		}
		already, err := b.posted.AlreadyPosted(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		if already {
			b.log.Debug("skip reddit rss item", "id", m.ID, "reason", "already_posted")
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func rssItemToMeme(item redditRSSItem, subreddit string, score int) (meme.Meme, string) {
	id := redditIDFromLink(item.Link)
	if id == "" {
		return meme.Meme{}, "missing_id"
	}
	mediaURL, kind, ok := rssMediaURL(item.Description)
	if !ok {
		return meme.Meme{}, "unsupported_media"
	}
	return meme.Meme{
		ID:        id,
		Title:     strings.TrimSpace(item.Title),
		Subreddit: subreddit,
		Permalink: redditPermalink(item.Link),
		MediaURL:  mediaURL,
		Kind:      kind,
		Score:     score,
	}, ""
}

func redditIDFromLink(link string) string {
	matches := redditPostIDRe.FindStringSubmatch(link)
	if len(matches) != 2 {
		return ""
	}
	return matches[1]
}

func rssMediaURL(description string) (string, meme.MediaKind, bool) {
	unescaped := stdhtml.UnescapeString(description)
	for _, candidate := range rssURLRe.FindAllString(unescaped, -1) {
		candidate = strings.TrimRight(candidate, ".,);")
		kind, mediaURL, ok := mediaKind(candidate, "")
		if ok {
			return mediaURL, kind, true
		}
	}
	return "", "", false
}
