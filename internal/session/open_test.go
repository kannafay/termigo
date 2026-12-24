package session

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/kannafay/termigo/internal/host"
)

type countedConnection struct{ stops int }

func (c *countedConnection) stop() { c.stops++ }

type closingConnection struct{ started, release chan struct{} }

func (c closingConnection) stop() {
	close(c.started)
	<-c.release
}

func TestShutdownWaitsForOpenAndClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil, "")
		old := closingConnection{make(chan struct{}), make(chan struct{})}
		s.tabs["old"] = old
		go s.Close("old")
		<-old.started

		late := &countedConnection{}
		started, release := make(chan struct{}), make(chan struct{})
		go func() {
			_, err := s.open(t.Context(), nil, Login{}, func(ctx context.Context, _ *host.Host, _ []host.Host, _ Login) (connection, error) {
				close(started)
				<-ctx.Done()
				<-release
				return late, nil
			})
			if err == nil {
				t.Error("published a session during shutdown")
			}
		}()
		<-started
		done := make(chan struct{}, 2)
		for range 2 {
			go func() {
				s.Shutdown()
				done <- struct{}{}
			}()
		}
		synctest.Wait()
		if len(done) != 0 {
			t.Error("shutdown returned during open")
		}
		close(release)
		synctest.Wait()
		if late.stops != 1 || len(done) != 0 {
			t.Errorf("shutdown missed cleanup: stops=%d returned=%d", late.stops, len(done))
		}
		close(old.release)
		<-done
		<-done
		if len(s.pending)+len(s.tabs) != 0 {
			t.Fatal("connections left after shutdown")
		}
	})
}

func TestCancelOpenDuringConnect(t *testing.T) {
	s := New(nil, t.TempDir())
	defer s.Shutdown()
	late := &countedConnection{}
	result, err := s.open(t.Context(), nil, Login{Attempt: "one"}, func(ctx context.Context, _ *host.Host, _ []host.Host, login Login) (connection, error) {
		if login.Attempt != "" || login.hasRouteState() {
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
	result, err := s.open(t.Context(), nil, Login{Attempt: "one"}, func(context.Context, *host.Host, []host.Host, Login) (connection, error) {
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
