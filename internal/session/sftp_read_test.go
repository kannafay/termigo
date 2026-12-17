package session

import (
	"context"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type slowPaths struct{ sftp.FileLister }

func (slowPaths) RealPath(path string) (string, error) {
	if path == "/slow" {
		time.Sleep(35 * time.Second)
	}
	return path, nil
}

type pipeTransport struct {
	ssh.Conn
	pipe net.Conn
}

func (c pipeTransport) Close() error { return c.pipe.Close() }

func TestProjectCloseWithActiveOperation(t *testing.T) {
	for _, stalled := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			s := New(nil, "")
			f := newFileSession(&ssh.Client{Conn: pipeTransport{pipe: a}}, nil)
			s.tabs["project"] = f
			started, cleaned := make(chan struct{}), make(chan struct{})
			go func() {
				_ = f.withOperation(t.Context(), "transfer", nil, func(ctx context.Context, _ func()) error {
					close(started)
					<-ctx.Done()
					if stalled {
						_, _ = a.Read(make([]byte, 1))
					} else {
						time.Sleep(100 * time.Millisecond) // Discard the staged upload.
					}
					close(cleaned)
					return ctx.Err()
				})
			}()
			<-started
			start := time.Now()
			s.Shutdown()
			select {
			case <-cleaned:
			default:
				t.Error("shutdown left project operation running")
			}
			if time.Since(start) > 3*time.Second {
				t.Error("unresponsive server delayed shutdown")
			}
			if err := b.SetDeadline(time.Now()); err == nil {
				t.Error("project transport still open")
			}
		})
	}
}

func TestDirectoryTimeoutKeepsSharedConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b := net.Pipe()
		defer a.Close()
		defer b.Close()
		handlers := sftp.InMemHandler()
		handlers.FileList = slowPaths{handlers.FileList}
		server := sftp.NewRequestServer(b, handlers)
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer server.Close()
			_ = server.Serve()
		}()
		client, err := sftp.NewClientPipe(a, a)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			_ = client.Close()
			<-done
		}()
		s := New(nil, "")
		transport := &ssh.Client{Conn: pipeTransport{pipe: a}}
		s.tabs["shared"] = newFileSession(transport, client)
		start := time.Now()
		if _, err := s.RemoteDirectory(t.Context(), "shared", "/slow"); err != errReadTimeout || time.Since(start) != 30*time.Second {
			t.Fatalf("slow directory took %v: %v", time.Since(start), err)
		}
		// The first REALPATH has no cancellation API and is still in flight.
		dir, err := s.RemoteDirectory(t.Context(), "shared", "/")
		if err != nil || dir.Path != "/" {
			t.Fatalf("other workspace lost the connection: %+v %v", dir, err)
		}
	})
}

func TestSharedReadQueueCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil, "")
		f := newFileSession(nil, nil)
		s.tabs["shared"] = f
		// An active transfer owns cancellation until its staging cleanup finishes.
		transfer, cancelTransfer := context.WithCancel(t.Context())
		defer cancelTransfer()
		f.cancel = cancelTransfer
		limit := cap(f.reads)
		entered := make(chan struct{}, limit+2)
		release := make(chan struct{})
		results := make(chan error, limit+2)
		run := func(ctx context.Context) {
			_, err := readRemote(ctx, f, time.Minute, func(context.Context, *sftp.Client) (int, error) {
				entered <- struct{}{}
				<-release // Simulate an SFTP call that cannot be interrupted.
				return 1, nil
			})
			results <- err
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		for range limit + 1 {
			go run(ctx)
		}
		synctest.Wait()
		if len(entered) != limit || len(results) != 0 {
			t.Fatalf("unexpected concurrency: started=%d, finished=%d", len(entered), len(results))
		}
		cancel()
		for range limit + 1 {
			if err := <-results; err != context.Canceled {
				t.Fatalf("read cancellation: %v", err)
			}
		}
		go run(t.Context())
		synctest.Wait()
		if len(entered) != limit || transfer.Err() != nil {
			t.Fatal("cancelled reads released in-flight slots or interrupted a transfer")
		}
		s.Close("shared")
		if err := <-results; err != errFileClosed {
			t.Fatalf("queued read survived session close: %v", err)
		}
		close(release)
		synctest.Wait()
		if len(f.reads) != 0 {
			t.Fatal("read slots not returned")
		}
	})
}
