package httpx

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"
)

type RequestFunc func(ctx context.Context) (*http.Request, error)

func Do(ctx context.Context, client *http.Client, retryMax int, makeReq RequestFunc) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt <= retryMax; attempt++ {
		req, err := makeReq(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err == nil && !retryable(resp.StatusCode) {
			return resp, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
		} else {
			lastErr = fmt.Errorf("http status %d", resp.StatusCode)
			drainAndClose(resp.Body)
		}
		if attempt == retryMax {
			break
		}
		wait := backoff(attempt)
		if resp != nil {
			wait = retryDelay(resp, wait)
		}
		if err := sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

func retryDelay(resp *http.Response, fallback time.Duration) time.Duration {
	if value := resp.Header.Get("Retry-After"); value != "" {
		if seconds, err := strconv.Atoi(value); err == nil {
			return time.Duration(seconds) * time.Second
		}
		if when, err := http.ParseTime(value); err == nil {
			return time.Until(when)
		}
	}
	if value := resp.Header.Get("X-Ratelimit-Reset"); value != "" {
		if seconds, err := strconv.ParseFloat(value, 64); err == nil {
			if d := time.Until(time.Unix(int64(seconds), 0)); d > 0 {
				return d
			}
		}
	}
	return fallback
}

func backoff(attempt int) time.Duration {
	seconds := math.Pow(2, float64(attempt))
	return time.Duration(seconds) * time.Second
}

func sleep(ctx context.Context, d time.Duration) error {
	if d < 0 {
		d = 0
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func drainAndClose(body io.ReadCloser) {
	defer body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 1024))
}
