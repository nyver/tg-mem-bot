package source

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"memtgbot/internal/httpx"
	"memtgbot/internal/meme"
	"memtgbot/internal/store"
)

type redditBase struct {
	client    *http.Client
	userAgent string
	topPeriod string
	postLimit int
	retryMax  int
	allowNSFW bool
	posted    store.Checker
	log       *slog.Logger
}

type redditListing struct {
	Data struct {
		Children []struct {
			Data redditPost `json:"data"`
		} `json:"children"`
	} `json:"data"`
}

type redditPost struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Subreddit string `json:"subreddit"`
	Permalink string `json:"permalink"`
	URL       string `json:"url"`
	Score     int    `json:"score"`
	PostHint  string `json:"post_hint"`
	Over18    bool   `json:"over_18"`
	Stickied  bool   `json:"stickied"`
	Spoiler   bool   `json:"spoiler"`
	IsVideo   bool   `json:"is_video"`
	IsGallery bool   `json:"is_gallery"`
	Media     struct {
		RedditVideo struct {
			FallbackURL string `json:"fallback_url"`
		} `json:"reddit_video"`
	} `json:"media"`
	GalleryData struct {
		Items []struct {
			MediaID string `json:"media_id"`
		} `json:"items"`
	} `json:"gallery_data"`
	MediaMetadata map[string]redditMediaMetaItem `json:"media_metadata"`
}

// redditMediaMetaItem represents one entry in media_metadata.
// The URL field s.u is HTML-entity-encoded by the Reddit API.
type redditMediaMetaItem struct {
	E string `json:"e"` // "Image", "AnimatedImage"
	S struct {
		U string `json:"u"` // HTML-entity-escaped URL
	} `json:"s"`
}

func (b redditBase) fetchTop(ctx context.Context, endpoint string, bearer string) ([]meme.Meme, error) {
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
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("reddit returned %d from %s: %s", resp.StatusCode, parsed.Host, summarizeBody(body))
	}

	var listing redditListing
	if err := json.NewDecoder(resp.Body).Decode(&listing); err != nil {
		return nil, err
	}
	return b.filter(ctx, listing)
}

func summarizeBody(body []byte) string {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return "empty response body"
	}
	if strings.Contains(strings.ToLower(text), "<html") || strings.Contains(strings.ToLower(text), "<body") {
		return "html response body"
	}
	const max = 300
	if len(text) > max {
		text = text[:max] + "..."
	}
	return text
}

func (b redditBase) filter(ctx context.Context, listing redditListing) ([]meme.Meme, error) {
	out := make([]meme.Meme, 0, len(listing.Data.Children))
	for _, child := range listing.Data.Children {
		post := child.Data
		m, reason := post.toMeme(b.allowNSFW)
		if reason != "" {
			b.log.Debug("skip reddit post", "id", post.ID, "reason", reason)
			continue
		}
		already, err := b.posted.AlreadyPosted(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		if already {
			b.log.Debug("skip reddit post", "id", post.ID, "reason", "already_posted")
			continue
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Score > out[j].Score
	})
	return out, nil
}

func (p redditPost) toMeme(allowNSFW bool) (meme.Meme, string) {
	switch {
	case p.ID == "":
		return meme.Meme{}, "missing_id"
	case p.Over18 && !allowNSFW:
		return meme.Meme{}, "nsfw"
	case p.Stickied:
		return meme.Meme{}, "stickied"
	case p.Spoiler:
		return meme.Meme{}, "spoiler"
	}

	if p.IsVideo {
		fallback := p.Media.RedditVideo.FallbackURL
		if fallback == "" {
			return meme.Meme{}, "missing_video_url"
		}
		return meme.Meme{
			ID:        p.ID,
			Title:     strings.TrimSpace(p.Title),
			Subreddit: p.Subreddit,
			Permalink: redditPermalink(p.Permalink),
			MediaURL:  fallback,
			Kind:      meme.MediaKindVideo,
			Score:     p.Score,
		}, ""
	}

	if p.IsGallery {
		urls := galleryURLs(p)
		switch len(urls) {
		case 0:
			return meme.Meme{}, "empty_gallery"
		case 1:
			// Single surviving image — publish as a plain photo to keep Kind consistent.
			return meme.Meme{
				ID:        p.ID,
				Title:     strings.TrimSpace(p.Title),
				Subreddit: p.Subreddit,
				Permalink: redditPermalink(p.Permalink),
				MediaURL:  urls[0],
				Kind:      meme.MediaKindPhoto,
				Score:     p.Score,
			}, ""
		default:
			return meme.Meme{
				ID:        p.ID,
				Title:     strings.TrimSpace(p.Title),
				Subreddit: p.Subreddit,
				Permalink: redditPermalink(p.Permalink),
				MediaURLs: urls,
				Kind:      meme.MediaKindAlbum,
				Score:     p.Score,
			}, ""
		}
	}

	if p.URL == "" {
		return meme.Meme{}, "missing_media_url"
	}

	kind, mediaURL, ok := mediaKind(p.URL, p.PostHint)
	if !ok {
		return meme.Meme{}, "unsupported_media"
	}
	return meme.Meme{
		ID:        p.ID,
		Title:     strings.TrimSpace(p.Title),
		Subreddit: p.Subreddit,
		Permalink: redditPermalink(p.Permalink),
		MediaURL:  mediaURL,
		Kind:      kind,
		Score:     p.Score,
	}, ""
}

// galleryURLs extracts ordered image URLs from a Reddit gallery post.
// The Reddit API HTML-entity-encodes URLs inside media_metadata, so we unescape them.
func galleryURLs(p redditPost) []string {
	urls := make([]string, 0, len(p.GalleryData.Items))
	for _, item := range p.GalleryData.Items {
		meta, ok := p.MediaMetadata[item.MediaID]
		if !ok {
			continue
		}
		rawURL := html.UnescapeString(meta.S.U)
		if rawURL == "" {
			continue
		}
		urls = append(urls, rawURL)
		if len(urls) == meme.AlbumMaxItems {
			break
		}
	}
	return urls
}

func mediaKind(rawURL, postHint string) (meme.MediaKind, string, bool) {
	lower := strings.ToLower(rawURL)
	clean := strings.Split(lower, "?")[0]
	switch {
	case strings.HasSuffix(clean, ".jpg"), strings.HasSuffix(clean, ".jpeg"), strings.HasSuffix(clean, ".png"):
		return meme.MediaKindPhoto, rawURL, true
	case postHint == "image":
		return meme.MediaKindPhoto, rawURL, true
	case strings.HasSuffix(clean, ".gif"):
		return meme.MediaKindAnimation, rawURL, true
	case strings.HasSuffix(clean, ".gifv"):
		return meme.MediaKindAnimation, strings.TrimSuffix(rawURL, ".gifv") + ".mp4", true
	case strings.HasSuffix(clean, ".mp4"):
		return meme.MediaKindAnimation, rawURL, true
	default:
		return "", "", false
	}
}

func redditPermalink(path string) string {
	if path == "" {
		return "https://www.reddit.com"
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return "https://www.reddit.com" + path
}
