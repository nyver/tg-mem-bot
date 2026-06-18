package store

import (
	"context"
	"testing"
	"time"
)

func TestSQLiteMarkAndCheckPosted(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLite(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	posted, err := s.AlreadyPosted(ctx, "abc")
	if err != nil {
		t.Fatal(err)
	}
	if posted {
		t.Fatal("unexpected posted id before mark")
	}
	if err := s.MarkPosted(ctx, "abc"); err != nil {
		t.Fatal(err)
	}
	posted, err = s.AlreadyPosted(ctx, "abc")
	if err != nil {
		t.Fatal(err)
	}
	if !posted {
		t.Fatal("expected id to be posted")
	}
	today, err := s.PostedToday(ctx, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if !today {
		t.Fatal("expected posted today")
	}
}

func TestSQLiteDeletePostedBefore(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLite(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	oldTime := time.Now().Add(-8 * 24 * time.Hour).UTC()
	newTime := time.Now().Add(-24 * time.Hour).UTC()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO posted(id, posted_at) VALUES(?, ?), (?, ?)`, "old", oldTime, "new", newTime); err != nil {
		t.Fatal(err)
	}

	deleted, err := s.DeletePostedBefore(ctx, time.Now().Add(-7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}

	posted, err := s.AlreadyPosted(ctx, "old")
	if err != nil {
		t.Fatal(err)
	}
	if posted {
		t.Fatal("old row was not deleted")
	}
	posted, err = s.AlreadyPosted(ctx, "new")
	if err != nil {
		t.Fatal(err)
	}
	if !posted {
		t.Fatal("new row should remain")
	}
}
