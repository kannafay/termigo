package session

import (
	"context"
	"testing"

	"github.com/kannafay/termigo/internal/host"
)

type countedConnection struct{ stops int }

func (c *countedConnection) stop() { c.stops++ }

func TestCancelOpenDuringConnect(t *testing.T) {
	s := New(nil, t.TempDir())
	defer s.Shutdown()
	late := &countedConnection{}
	result, err := s.open(t.Context(), nil, Login{Attempt: "one"}, func(ctx context.Context, _, _ *host.Host, login Login) (connection, error) {
		if login != (Login{}) {
			t.Fatal("attempt identifier reached authentication")
		}
		s.CancelOpen("another")
		if ctx.Err() != nil {
			t.Fatal("unrelated attempt interrupted")
		}
		if _, err := s.open(t.Context(), nil, Login{Attempt: "one"}, nil); err == nil {
			t.Fatal("duplicate attempt accepted")
		}
		s.CancelOpen("one")
		if ctx.Err() != context.Canceled {
			t.Fatal("pending connection was not cancelled")
		}
		// A native shell can finish starting even after cancellation.
		return late, nil
	})
	if err == nil || result.ID != "" || late.stops != 1 || len(s.pending) != 0 || len(s.tabs) != 0 {
		t.Fatalf("cancelled open: %+v, err=%v, stops=%d, pending=%d, tabs=%d", result, err, late.stops, len(s.pending), len(s.tabs))
	}
}

func TestCloseAfterOpenCompletes(t *testing.T) {
	s := New(nil, t.TempDir())
	defer s.Shutdown()
	active := &countedConnection{}
	result, err := s.open(t.Context(), nil, Login{Attempt: "one"}, func(context.Context, *host.Host, *host.Host, Login) (connection, error) {
		return active, nil
	})
	if err != nil || result.ID == "" || len(s.pending) != 0 {
		t.Fatalf("open: %+v, %v", result, err)
	}
	s.CancelOpen("one")
	s.Close(result.ID)
	s.Close(result.ID)
	if active.stops != 1 || len(s.tabs) != 0 {
		t.Fatalf("late session: stops=%d, tabs=%d", active.stops, len(s.tabs))
	}
}
