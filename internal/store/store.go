package store

import (
	"context"
	"time"
)

type Checker interface {
	AlreadyPosted(ctx context.Context, id string) (bool, error)
}

type Store interface {
	Checker
	PostedToday(ctx context.Context, loc *time.Location) (bool, error)
	MarkPosted(ctx context.Context, id string) error
	DeletePostedBefore(ctx context.Context, cutoff time.Time) (int64, error)
	Close() error
}

type NoopChecker struct{}

func (NoopChecker) AlreadyPosted(context.Context, string) (bool, error) {
	return false, nil
}
