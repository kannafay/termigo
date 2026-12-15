package host

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestHostLifecycle(t *testing.T) {
	dir := t.TempDir()
	book := New(dir)
	h := Host{Address: " [::1] ", User: " dev ", Port: 2222, Group: " 工作 "}
	list, err := book.Save(h)
	if err != nil || len(list) != 1 {
		t.Fatalf("create: %v", err)
	}
	saved := list[0]
	if saved.ID == "" || saved.Name != "::1" || saved.User != "dev" || saved.Group != "工作" {
		t.Fatalf("normalize: %+v", saved)
	}
	saved.Favorite = true
	saved.Name = "Local"
	if _, err = book.Save(saved); err != nil {
		t.Fatal(err)
	}
	restored, err := New(dir).Lookup(saved.ID)
	if err != nil || !reflect.DeepEqual(restored, saved) {
		t.Fatalf("restore: %+v %v", restored, err)
	}
	if list, err = book.Delete(saved.ID); err != nil || len(list) != 0 {
		t.Fatalf("delete: %v", err)
	}
	if _, err = book.Save(saved); err != ErrNotFound {
		t.Fatalf("stale update: %v", err)
	}
}

func TestLongHostnameAsDefaultName(t *testing.T) {
	book := New(t.TempDir())
	address := strings.Repeat("abc.", 25) + "example.test"
	_, err := book.Save(Host{Address: address, Port: 22, User: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := book.List()
	if err != nil || len(items) != 1 || items[0].Name != address {
		t.Fatalf("long address did not survive a reload: %v", err)
	}
}

func TestInvalidHost(t *testing.T) {
	good := Host{Address: "host.example", User: "dev", Port: 22}
	for _, bad := range []string{"", "user@example.test", "-target", "bad name", "example.com:22", "ssh://localhost", "::1%bad"} {
		h := good
		h.Address = bad
		if _, err := Normalize(h); err == nil {
			t.Errorf("accepted address %q", bad)
		}
	}
	for _, bad := range []string{"", "-user", "user@example", "test\nx"} {
		h := good
		h.User = bad
		if _, err := Normalize(h); err == nil {
			t.Errorf("accepted user %q", bad)
		}
	}
	for _, n := range []int{0, -1, 65536} {
		h := good
		h.Port = n
		if _, err := Normalize(h); err == nil {
			t.Errorf("accepted port %v", n)
		}
	}
}

func TestUnreadableStoreStaysUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hosts.json")
	if err := os.WriteFile(path, []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := New(dir).Save(Host{Address: "127.0.0.1", User: "local", Port: 22})
	if err == nil {
		t.Fatal("overwrote invalid store")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "incomplete" {
		t.Fatalf("file changed: %v", err)
	}
}
