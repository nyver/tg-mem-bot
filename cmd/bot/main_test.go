package main

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"memtgbot/internal/config"
	"memtgbot/internal/store"
)

// ── mock store for runHousekeeping tests ──────────────────────────────────────

type testStore struct {
	deleted int64
	delErr  error
}

func (s *testStore) AlreadyPosted(_ context.Context, _ string) (bool, error) { return false, nil }
func (s *testStore) MarkPosted(_ context.Context, _ string) error             { return nil }
func (s *testStore) PostedToday(_ context.Context, _ *time.Location) (bool, error) {
	return false, nil
}
func (s *testStore) DeletePostedBefore(_ context.Context, _ time.Time) (int64, error) {
	return s.deleted, s.delErr
}
func (s *testStore) Close() error { return nil }

var _ store.Store = (*testStore)(nil)

func TestPublicationTimeout(t *testing.T) {
	cases := []struct {
		httpTimeout time.Duration
		want        time.Duration
	}{
		{5 * time.Second, 30 * time.Second},  // 2×5=10s < 30s min → clamp to 30s
		{20 * time.Second, 40 * time.Second}, // 2×20=40s, in range
		{50 * time.Second, 90 * time.Second}, // 2×50=100s > 90s max → clamp to 90s
		{45 * time.Second, 90 * time.Second}, // 2×45=90s, at max
		{15 * time.Second, 30 * time.Second}, // 2×15=30s, at min
	}
	for _, tc := range cases {
		cfg := config.Config{HTTPTimeout: tc.httpTimeout}
		got := publicationTimeout(cfg)
		if got != tc.want {
			t.Errorf("publicationTimeout(%v) = %v, want %v", tc.httpTimeout, got, tc.want)
		}
	}
}

func TestNewCommandTimeout(t *testing.T) {
	cases := []struct {
		httpTimeout time.Duration
		want        time.Duration
	}{
		{5 * time.Second, 15 * time.Second},         // 2×5=10s < 15s min → clamp to 15s
		{15 * time.Second, 30 * time.Second},         // 2×15=30s, in range
		{35 * time.Second, 60 * time.Second},         // 2×35=70s > 60s max → clamp to 60s
		{30 * time.Second, 60 * time.Second},         // 2×30=60s, at max
		{7500 * time.Millisecond, 15 * time.Second},  // 2×7.5=15s, at min
	}
	for _, tc := range cases {
		cfg := config.Config{HTTPTimeout: tc.httpTimeout}
		got := newCommandTimeout(cfg)
		if got != tc.want {
			t.Errorf("newCommandTimeout(%v) = %v, want %v", tc.httpTimeout, got, tc.want)
		}
	}
}

// ── runHousekeeping ───────────────────────────────────────────────────────────

func TestRunHousekeeping_RetentionDisabled(t *testing.T) {
	cfg := config.Config{HousekeepingRetentionDays: 0}
	st := &testStore{}
	// Should return nil without calling DeletePostedBefore.
	if err := runHousekeeping(context.Background(), cfg, st, noopLogger()); err != nil {
		t.Fatal(err)
	}
}

func TestRunHousekeeping_DeletesOldRecords(t *testing.T) {
	cfg := config.Config{HousekeepingRetentionDays: 7}
	st := &testStore{deleted: 5}
	if err := runHousekeeping(context.Background(), cfg, st, noopLogger()); err != nil {
		t.Fatal(err)
	}
}

func TestRunHousekeeping_DeleteReturnsZero(t *testing.T) {
	cfg := config.Config{HousekeepingRetentionDays: 7}
	st := &testStore{deleted: 0}
	if err := runHousekeeping(context.Background(), cfg, st, noopLogger()); err != nil {
		t.Fatal(err)
	}
}

func TestRunHousekeeping_StoreError(t *testing.T) {
	cfg := config.Config{HousekeepingRetentionDays: 7}
	st := &testStore{delErr: context.DeadlineExceeded}
	if err := runHousekeeping(context.Background(), cfg, st, noopLogger()); err == nil {
		t.Fatal("expected error from store")
	}
}

// noopLogger returns a logger that discards all output.
func noopLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(noopWriter{}, nil))
}

type noopWriter struct{}

func (noopWriter) Write(p []byte) (int, error) { return len(p), nil }
