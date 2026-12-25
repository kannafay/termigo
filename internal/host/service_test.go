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

func TestStartupCommandNormalization(t *testing.T) {
	book := New(t.TempDir())
	list, err := book.Save(Host{
		Address:        "app.test",
		User:           "ops",
		Port:           22,
		StartupCommand: "cd /srv/app\r\n\tls -la\r",
	})
	if err != nil {
		t.Fatal(err)
	}
	if list[0].StartupCommand != "cd /srv/app\n\tls -la\n" {
		t.Fatalf("unexpected normalized command: %q", list[0].StartupCommand)
	}
	h, err := Normalize(Host{Address: "app.test", User: "ops", Port: 22, StartupCommand: "   \r\n\t "})
	if err != nil || h.StartupCommand != "" {
		t.Fatalf("whitespace-only command should clear: %q %v", h.StartupCommand, err)
	}
	for _, bad := range []string{
		strings.Repeat("a", MaxStartupCommandBytes+1),
		"echo \x1b[31mhi",
		"echo \x00",
		"echo a\u2028b",
	} {
		if _, err := Normalize(Host{Address: "app.test", User: "ops", Port: 22, StartupCommand: bad}); err == nil {
			t.Errorf("accepted invalid startup command: %q", bad)
		}
	}
}

func TestReorderPreservesSecretsAndValidatesInput(t *testing.T) {
	dir := t.TempDir()
	book := New(dir)
	if err := book.UnlockVault("master-pass", true); err != nil {
		t.Fatal(err)
	}
	h1List, err := book.SaveCredential(
		Host{Name: "Alpha", Address: "10.0.0.1", User: "root", Port: 22, Group: "Prod", Auth: AuthPassword},
		CredentialEdit{Action: "store", Secret: "secret-password"},
	)
	if err != nil {
		t.Fatal(err)
	}
	h2List, err := book.Save(Host{Name: "Beta", Address: "10.0.0.2", User: "root", Port: 22, Group: "Prod"})
	if err != nil {
		t.Fatal(err)
	}
	h3List, err := book.Save(Host{Name: "Gamma", Address: "10.0.0.3", User: "root", Port: 22, Group: ""})
	if err != nil {
		t.Fatal(err)
	}
	id1, id2, id3 := h1List[0].ID, h2List[1].ID, h3List[2].ID

	reordered, err := book.Reorder([]HostOrder{
		{ID: id3, Group: "Dev"},
		{ID: id1, Group: " Dev "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(reordered) != 3 || reordered[0].ID != id3 || reordered[1].ID != id1 || reordered[2].ID != id2 {
		t.Fatalf("unexpected order: %+v", reordered)
	}
	if reordered[0].Group != "Dev" || reordered[1].Group != "Dev" || reordered[2].Group != "Prod" {
		t.Fatalf("unexpected groups: %+v", reordered)
	}
	if !reordered[1].HasSecret {
		t.Fatal("secret flag lost after reorder")
	}
	secret, err := book.credential(reordered[1])
	if err != nil || string(secret) != "secret-password" {
		t.Fatalf("sealed password corrupted after reorder: %q %v", string(secret), err)
	}

	// Reject duplicate ID, unknown ID and invalid group without modifying stored file.
	if _, err := book.Reorder([]HostOrder{{ID: id1, Group: "Dev"}, {ID: id1, Group: "Dev"}}); err == nil {
		t.Fatal("accepted duplicate ID")
	}
	if _, err := book.Reorder([]HostOrder{{ID: "missing", Group: "Dev"}}); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := book.Reorder([]HostOrder{{ID: id1, Group: "bad\nname"}}); err == nil {
		t.Fatal("accepted control character in group")
	}
	reloaded, err := New(dir).List()
	if err != nil || len(reloaded) != 3 || reloaded[0].ID != id3 || reloaded[1].ID != id1 || reloaded[2].ID != id2 {
		t.Fatalf("order changed after failed validation: %+v %v", reloaded, err)
	}
}

func TestResetAllClearsHostsAndVault(t *testing.T) {
	dir := t.TempDir()
	book := New(dir)
	book.EnableAutoVault()

	items, err := book.SaveCredential(
		Host{Name: "Prod", Address: "10.0.0.1", User: "root", Port: 22, Auth: AuthPassword},
		CredentialEdit{Action: "store", Secret: "top-secret"},
	)
	if err != nil || len(items) != 1 || !items[0].HasSecret {
		t.Fatalf("save before reset: %+v %v", items, err)
	}

	if err := book.ResetAll(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hosts.json")); !os.IsNotExist(err) {
		t.Fatalf("expected hosts.json removed, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vault.json")); !os.IsNotExist(err) {
		t.Fatalf("expected vault.json removed, got %v", err)
	}
	after, err := book.List()
	if err != nil || len(after) != 0 {
		t.Fatalf("expected empty list after reset: %+v %v", after, err)
	}

	// Saving a brand-new encrypted host after ResetAll creates a fresh vault cleanly.
	fresh, err := book.SaveCredential(
		Host{Name: "Fresh", Address: "10.0.0.2", User: "ops", Port: 22, Auth: AuthPassword},
		CredentialEdit{Action: "store", Secret: "new-secret"},
	)
	if err != nil || len(fresh) != 1 || !fresh[0].HasSecret {
		t.Fatalf("save after reset failed: %+v %v", fresh, err)
	}
	secret, err := book.credential(fresh[0])
	if err != nil || string(secret) != "new-secret" {
		t.Fatalf("recreated vault credential mismatch: %q %v", string(secret), err)
	}
}
