package publisher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// ── handleCommand ─────────────────────────────────────────────────────────────

func TestHandleCommand_Start(t *testing.T) {
	tg := &Telegram{}
	got := tg.handleCommand(context.Background(), slog.Default(), 123, "/start", nil)
	if got == "" {
		t.Fatal("expected non-empty response for /start")
	}
}

func TestHandleCommand_Help(t *testing.T) {
	tg := &Telegram{}
	got := tg.handleCommand(context.Background(), slog.Default(), 123, "/help", nil)
	if got == "" {
		t.Fatal("expected non-empty response for /help")
	}
}

func TestHandleCommand_NewNilHandler(t *testing.T) {
	tg := &Telegram{}
	got := tg.handleCommand(context.Background(), slog.Default(), 123, "/new", nil)
	if got == "" {
		t.Fatal("expected response when handler is nil")
	}
}

func TestHandleCommand_NewSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"ok":true}`)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	handler := func(ctx context.Context) (bool, error) { return true, nil }
	got := tg.handleCommand(context.Background(), slog.Default(), 123, "/new", handler)
	if got == "" {
		t.Fatal("expected non-empty success response")
	}
}

func TestHandleCommand_NewNotPublished(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"ok":true}`)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	handler := func(ctx context.Context) (bool, error) { return false, nil }
	got := tg.handleCommand(context.Background(), slog.Default(), 123, "/new", handler)
	if got == "" {
		t.Fatal("expected non-empty 'no meme' response")
	}
}

func TestHandleCommand_NewHandlerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"ok":true}`)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	handler := func(ctx context.Context) (bool, error) {
		return false, errors.New("something went wrong")
	}
	got := tg.handleCommand(context.Background(), slog.Default(), 123, "/new", handler)
	if got == "" {
		t.Fatal("expected non-empty error response")
	}
}

func TestHandleCommand_Unknown(t *testing.T) {
	tg := &Telegram{}
	got := tg.handleCommand(context.Background(), slog.Default(), 123, "/unknown", nil)
	if got != "" {
		t.Fatalf("expected empty response for unknown command, got %q", got)
	}
}

// ── getUpdates ─────────────────────────────────────────────────────────────────

func TestGetUpdates_Success(t *testing.T) {
	updates := telegramUpdatesResponse{
		OK: true,
		Result: []telegramUpdate{
			{
				UpdateID: 1,
				Message: telegramMessage{
					MessageID: 1,
					Text:      "/new",
					Chat:      telegramChat{ID: 12345},
				},
			},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(updates)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	result, err := tg.getUpdates(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 update, got %d", len(result))
	}
	if result[0].Message.Text != "/new" {
		t.Fatalf("text = %q", result[0].Message.Text)
	}
}

func TestGetUpdates_WithOffset(t *testing.T) {
	var gotOffset string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOffset = r.URL.Query().Get("offset")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(telegramUpdatesResponse{OK: true})
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	tg.getUpdates(context.Background(), 42)
	if gotOffset != "42" {
		t.Fatalf("offset = %q, want 42", gotOffset)
	}
}

func TestGetUpdates_Non2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	_, err := tg.getUpdates(context.Background(), 0)
	if err == nil {
		t.Fatal("expected error for 401")
	}
}

func TestGetUpdates_NotOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(telegramUpdatesResponse{OK: false})
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	_, err := tg.getUpdates(context.Background(), 0)
	if err == nil {
		t.Fatal("expected error for ok=false")
	}
}

// ── sendMessage ───────────────────────────────────────────────────────────────

func TestSendMessage_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	if err := tg.sendMessage(context.Background(), 12345, "hello"); err != nil {
		t.Fatal(err)
	}
}

func TestSendMessage_Non2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	if err := tg.sendMessage(context.Background(), 12345, "hello"); err == nil {
		t.Fatal("expected error for 403")
	}
}

// ── ListenCommands ────────────────────────────────────────────────────────────

func TestListenCommands_ExitsOnContextCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(telegramUpdatesResponse{OK: true, Result: []telegramUpdate{}})
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately so ListenCommands exits on first check

	tg := newTestTelegram(srv)
	done := make(chan struct{})
	go func() {
		tg.ListenCommands(ctx, slog.Default(), nil)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ListenCommands did not exit after context was cancelled")
	}
}

func TestListenCommands_ProcessesUpdate(t *testing.T) {
	// First call returns an update, second call returns empty (causing the loop
	// to exit when context is cancelled after the first cycle).
	callCount := 0
	published := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		if callCount == 1 {
			update := telegramUpdatesResponse{
				OK: true,
				Result: []telegramUpdate{{
					UpdateID: 1,
					Message: telegramMessage{
						Text: "/new",
						Chat: telegramChat{ID: 123},
					},
				}},
			}
			json.NewEncoder(w).Encode(update)
		} else {
			// Cancel context so the loop exits after processing
			cancel()
			json.NewEncoder(w).Encode(telegramUpdatesResponse{OK: true})
		}
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	done := make(chan struct{})
	go func() {
		tg.ListenCommands(ctx, slog.Default(), func(ctx context.Context) (bool, error) {
			published <- struct{}{}
			return true, nil
		})
		close(done)
	}()

	select {
	case <-published:
		cancel()
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatal("handler was never called")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ListenCommands did not exit")
	}
}

func TestListenCommands_HandlesPollingError(t *testing.T) {
	// Server returns error on first call then cancels context to exit.
	callCount := 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		cancel()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(telegramUpdatesResponse{OK: true})
	}))
	defer srv.Close()

	tg := newTestTelegram(srv)
	// Reduce sleep timer by shrinking the 5s wait via a short context timeout.
	// We need a faster test — just confirm it doesn't panic.
	fastCtx, fastCancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer fastCancel()

	done := make(chan struct{})
	go func() {
		tg.ListenCommands(fastCtx, slog.Default(), nil)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("ListenCommands did not exit after context timeout")
	}
}
