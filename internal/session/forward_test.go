package session

import (
	"slices"
	"testing"

	"github.com/kannafay/termigo/internal/host"
)

func TestAppendForwards(t *testing.T) {
	t.Parallel()
	local := host.Forward{Direction: host.ForwardLocal, ListenPort: 3000, Address: "::1", Port: 8000}
	remote := host.Forward{Direction: host.ForwardRemote, ListenPort: 4000, Address: "dev.test", Port: 9000}
	dynamic := host.Forward{Direction: host.ForwardDynamic, ListenPort: 1080}
	off := local
	off.Disabled = true
	for _, tc := range []struct {
		name  string
		rules []host.Forward
		want  []string
	}{
		{"existing host", nil, []string{"-v"}},
		{"disabled", []host.Forward{off}, []string{"-v"}},
		{
			"mixed",
			[]host.Forward{local, off, remote, dynamic},
			[]string{"-v", "-L", "127.0.0.1:3000:[::1]:8000", "-R", "127.0.0.1:4000:dev.test:9000", "-D", "127.0.0.1:1080", "-o", "ExitOnForwardFailure=yes"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := appendForwards([]string{"-v"}, tc.rules); !slices.Equal(got, tc.want) {
				t.Fatalf("args: %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRejectChangedForwardOnReconnect(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	list, err := book.Save(host.Host{User: "dev", Address: "example.test", Port: 22})
	if err != nil {
		t.Fatal(err)
	}
	original := list[0]
	edited := original
	edited.Forwards = []host.Forward{{Direction: host.ForwardRemote, ListenPort: 7000, Address: "localhost", Port: 5000}}
	if _, err := book.Save(edited); err != nil {
		t.Fatal(err)
	}
	if _, err := s.resolve(&original); err == nil {
		t.Fatal("stale session silently accepted new forwarding rule")
	}
	if _, err := s.resolve(&edited); err != nil {
		t.Fatal(err)
	}
}
