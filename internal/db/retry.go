package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Retry runs fn up to three times while PostgreSQL is briefly unreachable. Errors that may
// have reached the server are returned at once, so a write is never applied twice.
func Retry[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	delay := 100 * time.Millisecond
	for attempt := 1; ; attempt++ {
		v, err := fn()
		if err == nil || attempt == 3 || !neverSent(err) {
			return v, err
		}
		select {
		case <-ctx.Done():
			return v, err
		case <-time.After(delay):
			delay *= 3
		}
	}
}

func neverSent(err error) bool {
	var connectErr *pgconn.ConnectError
	return errors.As(err, &connectErr) || pgconn.SafeToRetry(err)
}
