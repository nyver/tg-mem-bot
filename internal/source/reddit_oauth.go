package source

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"memtgbot/internal/httpx"
	"memtgbot/internal/meme"
)

type redditOAuthSource struct {
	redditBase
	clientID     string
	clientSecret string
	username     string
	password     string

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

type redditTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

func (s *redditOAuthSource) Top(ctx context.Context, subreddits []string) ([]meme.Meme, error) {
	token, err := s.bearer(ctx)
	if err != nil {
		return nil, err
	}
	var all []meme.Meme
	for _, sub := range subreddits {
		endpoint := fmt.Sprintf("https://oauth.reddit.com/r/%s/top", sub)
		items, err := s.fetchTop(ctx, endpoint, token)
		if err != nil {
			return nil, fmt.Errorf("fetch oauth reddit r/%s: %w", sub, err)
		}
		all = append(all, items...)
	}
	sortMemes(all)
	return all, nil
}

func (s *redditOAuthSource) bearer(ctx context.Context) (string, error) {
	s.mu.Lock()
	if s.token != "" && time.Now().Before(s.expiresAt.Add(-time.Minute)) {
		token := s.token
		s.mu.Unlock()
		return token, nil
	}
	s.mu.Unlock()

	form := url.Values{}
	form.Set("grant_type", "password")
	form.Set("username", s.username)
	form.Set("password", s.password)

	resp, err := httpx.Do(ctx, s.client, s.retryMax, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.reddit.com/api/v1/access_token", strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth(s.clientID, s.clientSecret)
		req.Header.Set("User-Agent", s.userAgent)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return req, nil
	})
	if err != nil {
		return "", fmt.Errorf("request reddit oauth token: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("reddit oauth token status %d", resp.StatusCode)
	}
	var tokenResp redditTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", err
	}
	if tokenResp.AccessToken == "" {
		return "", fmt.Errorf("reddit oauth response did not include access_token")
	}
	expiresIn := time.Duration(tokenResp.ExpiresIn) * time.Second
	if expiresIn <= 0 {
		expiresIn = time.Hour
	}

	s.mu.Lock()
	s.token = tokenResp.AccessToken
	s.expiresAt = time.Now().Add(expiresIn)
	token := s.token
	s.mu.Unlock()
	return token, nil
}
