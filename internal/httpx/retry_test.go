package httpx

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRetryable(t *testing.T) {
	cases := []struct {
		status int
		want   bool
	}{
		{200, false},
		{201, false},
		{301, false},
		{400, false},
		{404, false},
		{429, true},
		{500, true},
		{502, true},
		{503, true},
	}
	for _, tc := range cases {
		if got := retryable(tc.status); got != tc.want {
			t.Errorf("retryable(%d) = %v, want %v", tc.status, got, tc.want)
		}
	}
}

func TestBackoff(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 1 * time.Second},
		{1, 2 * time.Second},
		{2, 4 * time.Second},
		{3, 8 * time.Second},
	}
	for _, tc := range cases {
		if got := backoff(tc.attempt); got != tc.want {
			t.Errorf("backoff(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestRetryDelay_RetryAfterSeconds(t *testing.T) {
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("Retry-After", "30")
	got := retryDelay(resp, 5*time.Second)
	if got != 30*time.Second {
		t.Fatalf("got %v, want 30s", got)
	}
}

func TestRetryDelay_RetryAfterDate(t *testing.T) {
	future := time.Now().Add(20 * time.Second).UTC().Format(http.TimeFormat)
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("Retry-After", future)
	got := retryDelay(resp, 1*time.Second)
	if got < 18*time.Second || got > 22*time.Second {
		t.Fatalf("got %v, want ~20s", got)
	}
}

func TestRetryDelay_XRatelimitResetFuture(t *testing.T) {
	future := time.Now().Add(10 * time.Second)
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("X-Ratelimit-Reset", fmt.Sprintf("%d", future.Unix()))
	got := retryDelay(resp, 1*time.Second)
	if got < 9*time.Second || got > 11*time.Second {
		t.Fatalf("got %v, want ~10s", got)
	}
}

func TestRetryDelay_XRatelimitResetPast(t *testing.T) {
	past := time.Now().Add(-10 * time.Second)
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("X-Ratelimit-Reset", fmt.Sprintf("%d", past.Unix()))
	got := retryDelay(resp, 5*time.Second)
	if got != 5*time.Second {
		t.Fatalf("got %v, want 5s fallback for past timestamp", got)
	}
}

func TestRetryDelay_Fallback(t *testing.T) {
	resp := &http.Response{Header: make(http.Header)}
	got := retryDelay(resp, 7*time.Second)
	if got != 7*time.Second {
		t.Fatalf("got %v, want 7s", got)
	}
}

func TestDo_SuccessFirstAttempt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	resp, err := Do(context.Background(), srv.Client(), 0, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestDo_Non2xxNotRetried(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	// 404 is not retryable: Do returns the response immediately without retrying.
	resp, err := Do(context.Background(), srv.Client(), 3, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (404 is not retryable)", calls)
	}
}

func TestDo_RetriesOn500ThenSucceeds(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusInternalServerError)
		} else {
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	resp, err := Do(context.Background(), srv.Client(), 1, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestDo_ExhaustsRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	// retryMax=0 means one attempt only, no sleep between retries.
	_, err := Do(context.Background(), srv.Client(), 0, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	})
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDo_ContextAlreadyCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Do(ctx, srv.Client(), 0, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	})
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestSleep_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	err := sleep(ctx, 10*time.Second)
	if err == nil {
		t.Fatal("expected context error")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("sleep did not cancel quickly: %v", time.Since(start))
	}
}

func TestSleep_NegativeDuration(t *testing.T) {
	start := time.Now()
	if err := sleep(context.Background(), -1*time.Second); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("negative sleep took too long")
	}
}

func TestDrainAndClose(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 2048)))
	}))
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	drainAndClose(resp.Body)
}
