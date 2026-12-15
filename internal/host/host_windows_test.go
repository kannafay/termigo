package host

import (
	"path/filepath"
	"testing"
)

func TestAuthentication(t *testing.T) {
	item := Host{User: "user", Address: "db.example.test", Port: 22, Auth: AuthKey}
	for name, path := range map[string]string{
		"empty": "", "relative": "id_ed25519", "network": `\\server\share\key`,
		"unc": "//server/key", "variable": `C:\${HOME}\key`, "token": `C:\%h\key`,
		"device": `C:\keys\nul`, "stream": `C:\keys\key:stream`,
	} {
		t.Run(name, func(t *testing.T) {
			h := item
			h.IdentityFile = path
			if _, err := Normalize(h); err == nil {
				t.Fatalf("accepted %q", path)
			}
		})
	}
	item.IdentityFile = filepath.Join(t.TempDir(), "测试 key")
	book := New(t.TempDir())
	got, err := book.Save(item)
	if err != nil || got[0].IdentityFile != item.IdentityFile {
		t.Fatalf("save key: %v", err)
	}
	h := got[0]
	h.Auth = AuthPassword
	if _, err := book.Save(h); err != nil {
		t.Fatal(err)
	}
	saved, err := book.Lookup(h.ID)
	if err != nil || saved.IdentityFile != "" || saved.Auth != AuthPassword {
		t.Fatalf("stale identity: %+v %v", saved, err)
	}
	h.Auth = "invalid"
	if _, err := book.Save(h); err == nil {
		t.Fatal("accepted unknown method")
	}
}
