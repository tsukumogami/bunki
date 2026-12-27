package main

import (
	"context"
	"time"
)

// clock is the time the run's limits are read from, which tests move by hand.
type clock interface {
	Now() time.Time
	// Sleep waits d, or until ctx is done, and then returns its error.
	Sleep(ctx context.Context, d time.Duration) error
	// WithDeadline is ctx, done at at as well.
	WithDeadline(ctx context.Context, at time.Time) (context.Context, context.CancelFunc)
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (realClock) WithDeadline(ctx context.Context, at time.Time) (context.Context, context.CancelFunc) {
	return context.WithDeadline(ctx, at)
}
