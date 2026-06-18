package source

import (
	"context"
	"fmt"
	"strings"

	"memtgbot/internal/meme"
)

type redditPublicSource struct {
	redditBase
}

func (s *redditPublicSource) Top(ctx context.Context, subreddits []string) ([]meme.Meme, error) {
	var all []meme.Meme
	var failures []string
	for _, sub := range subreddits {
		items, err := s.fetchPublicSubreddit(ctx, sub)
		if err != nil {
			failures = append(failures, err.Error())
			s.log.Warn("public reddit subreddit failed", "subreddit", sub, "error", err)
			continue
		}
		all = append(all, items...)
	}
	if len(all) == 0 && len(failures) > 0 {
		return nil, fmt.Errorf("fetch public reddit failed: %s", strings.Join(failures, "; "))
	}
	sortMemes(all)
	return all, nil
}

func (s *redditPublicSource) fetchPublicSubreddit(ctx context.Context, sub string) ([]meme.Meme, error) {
	endpoints := []string{
		fmt.Sprintf("https://www.reddit.com/r/%s/top.json", sub),
		fmt.Sprintf("https://api.reddit.com/r/%s/top", sub),
		fmt.Sprintf("https://old.reddit.com/r/%s/top.json", sub),
	}
	rssEndpoints := []string{
		fmt.Sprintf("https://www.reddit.com/r/%s/top/.rss", sub),
		fmt.Sprintf("https://old.reddit.com/r/%s/top/.rss", sub),
	}

	var failures []string
	for _, endpoint := range endpoints {
		items, err := s.fetchTop(ctx, endpoint, "")
		if err == nil {
			return items, nil
		}
		failures = append(failures, err.Error())
	}
	for _, endpoint := range rssEndpoints {
		items, err := s.fetchTopRSS(ctx, endpoint, sub)
		if err == nil {
			return items, nil
		}
		failures = append(failures, err.Error())
	}
	return nil, fmt.Errorf("fetch public reddit r/%s: %s", sub, strings.Join(failures, "; "))
}
