package host

import (
	"slices"
	"testing"
)

func TestNormalizeForwards(t *testing.T) {
	t.Parallel()
	local := Forward{Direction: ForwardLocal, ListenPort: 8000, Address: "db.example.test", Port: 5432}
	for _, tc := range []struct {
		name string
		edit func(*Forward)
	}{
		{"direction", func(r *Forward) { r.Direction = "unknown" }},
		{"zero listen port", func(r *Forward) { r.ListenPort = 0 }},
		{"large target port", func(r *Forward) { r.Port = 65536 }},
		{"invalid address", func(r *Forward) { r.Address = "host:80 -o" }},
		{"socket path", func(r *Forward) { r.Address = "/tmp/example" }},
		{"disabled malformed rule", func(r *Forward) { r.Disabled, r.Address = true, "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rule := local
			tc.edit(&rule)
			if _, err := Normalize(Host{User: "dev", Address: "example.test", Port: 22, Forwards: []Forward{rule}}); err == nil {
				t.Fatal("accepted invalid rule")
			}
		})
	}
}

func TestForwardStorage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	book := New(dir)
	h := Host{User: "dev", Address: "example.test", Port: 22, Forwards: []Forward{
		{Direction: ForwardLocal, ListenPort: 8000, Address: " [::1] ", Port: 3000},
		{Direction: ForwardRemote, ListenPort: 8000, Address: "127.0.0.1", Port: 4000},
		{Direction: ForwardLocal, ListenPort: 8000, Address: "other.test", Port: 5000, Disabled: true},
	}}
	list, err := book.Save(h)
	if err != nil {
		t.Fatal(err)
	}
	if h.Forwards[0].Address != " [::1] " {
		t.Fatal("modified caller's draft")
	}
	wanted := list[0]
	if wanted.Forwards[0].Address != "::1" {
		t.Fatal("IPv6 brackets not normalized")
	}
	h.ID = wanted.ID
	h.Forwards[2].Disabled = false
	if _, err = book.Save(h); err == nil {
		t.Fatal("duplicate local listener accepted")
	}
	got, err := New(dir).Lookup(h.ID)
	if err != nil || !slices.Equal(got.Forwards, wanted.Forwards) {
		t.Fatalf("restore: %+v %v", got, err)
	}
	got.Forwards = nil
	if _, err := book.Save(got); err != nil {
		t.Fatal(err)
	}
	if got, err := book.Lookup(h.ID); err != nil || len(got.Forwards) != 0 {
		t.Fatal("did not clear forwards")
	}
}

func TestDynamicForwards(t *testing.T) {
	t.Parallel()
	normalized, err := Normalize(Host{
		User: "dev", Address: "example.test", Port: 22,
		Forwards: []Forward{
			{Direction: ForwardDynamic, ListenPort: 1080, Address: "ignored.test", Port: 9999},
			{Direction: ForwardRemote, ListenPort: 1080, Address: "127.0.0.1", Port: 3000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Forwards[0].Address != "" || normalized.Forwards[0].Port != 0 {
		t.Fatalf("dynamic forward kept target fields: %+v", normalized.Forwards[0])
	}
	if _, err := Normalize(Host{
		User: "dev", Address: "example.test", Port: 22,
		Forwards: []Forward{
			{Direction: ForwardLocal, ListenPort: 1080, Address: "127.0.0.1", Port: 80},
			{Direction: ForwardDynamic, ListenPort: 1080},
		},
	}); err == nil {
		t.Fatal("local and dynamic forward collision accepted")
	}
	if _, err := Normalize(Host{
		User: "dev", Address: "example.test", Port: 22,
		Forwards: []Forward{{Direction: ForwardDynamic, ListenPort: 0}},
	}); err == nil {
		t.Fatal("zero dynamic listen port accepted")
	}
}
