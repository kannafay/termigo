package session

import (
	"context"
	"time"

	"github.com/pkg/sftp"
)

// Directory and editor reads share a bounded queue on the authenticated
// client. They never take the exclusive transfer / mutation slot.
func readRemote[T any](
	ctx context.Context, s *Service, id string, timeout time.Duration,
	read func(context.Context, *sftp.Client) (T, error),
) (T, error) {
	var zero T
	f, ok := s.get(id).(*fileSession)
	if !ok {
		return zero, errFileClosed
	}
	ctx, cancel := context.WithTimeoutCause(ctx, timeout, errReadTimeout)
	defer cancel()
	select {
	case <-f.done:
		return zero, errFileClosed
	case <-ctx.Done():
		return zero, context.Cause(ctx)
	case f.reads <- struct{}{}:
	}

	// REALPATH, OPEN and CLOSE can outlive the caller. Keep their slot until
	// the actual call returns, and never close a sibling workspace's transport.
	type response struct {
		value T
		err   error
	}
	result := make(chan response, 1)
	go func() {
		defer func() { <-f.reads }()
		select {
		case <-f.done:
			return
		case <-ctx.Done():
			return
		default:
		}
		value, err := read(ctx, f.client)
		result <- response{value, err}
	}()
	select {
	case <-f.done:
		return zero, errFileClosed
	case <-ctx.Done():
		return zero, context.Cause(ctx)
	case r := <-result:
		if err := context.Cause(ctx); err != nil {
			return zero, err
		}
		return r.value, r.err
	}
}
