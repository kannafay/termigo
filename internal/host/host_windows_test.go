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

func TestHostIconAndColor(t *testing.T) {
	base := Host{User: "ops", Address: "10.0.0.10", Port: 22}
	for _, icon := range []string{"", "server", "database", "cloud", "hard-drive", "flask", "home", "ubuntu", "debian", "linux", "centos", "rockylinux", "almalinux", "redhat", "fedora", "archlinux", "opensuse", "nixos", "freebsd", "windows", "macos", "kali", "raspberrypi", "docker", "kubernetes"} {
		for _, color := range []string{"", "default", "purple", "red", "orange", "green", "cyan", "blue", "pink", "gray"} {
			h := base
			h.Icon = icon
			h.Color = color
			got, err := Normalize(h)
			if err != nil {
				t.Fatalf("Normalize(icon=%q, color=%q) failed: %v", icon, color, err)
			}
			wantIcon := icon
			if wantIcon == "server" {
				wantIcon = ""
			}
			wantColor := color
			if wantColor == "default" || wantColor == "purple" {
				wantColor = ""
			}
			if got.Icon != wantIcon || got.Color != wantColor {
				t.Fatalf("got (%q, %q), want (%q, %q)", got.Icon, got.Color, wantIcon, wantColor)
			}
		}
	}
	mixed := base
	mixed.Icon = " Ubuntu "
	got, err := Normalize(mixed)
	if err != nil || got.Icon != "ubuntu" {
		t.Fatalf("Normalize(Ubuntu) = (%q, %v), want ubuntu", got.Icon, err)
	}
	badIcon := base
	badIcon.Icon = "custom.png"
	if _, err := Normalize(badIcon); err == nil {
		t.Fatal("accepted unknown icon")
	}
	badColor := base
	badColor.Color = "#123456"
	if _, err := Normalize(badColor); err == nil {
		t.Fatal("accepted unknown color")
	}
}
