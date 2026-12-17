//go:build integration

package host

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/kannafay/termigo/internal/config"
	"golang.org/x/crypto/ssh"
)

// Set TERMIGO_TEST_VOLUME to exercise a second drive and a fresh user profile.
func TestPortableHandoff(t *testing.T) {
	const password = "fixture-only-password"
	if os.Getenv("TERMIGO_TEST_RECEIVER") == "1" {
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		profile, err := config.Resolve(filepath.Join(cwd, "Termigo.exe"), false)
		if err != nil || !profile.Portable || profile.Directory != filepath.Join(cwd, "data") {
			t.Fatalf("portable profile: %+v %v", profile, err)
		}
		s := New(profile.Directory)
		requireVaultState(t, s, "locked")
		if s.UnlockVault("incorrect-password", false) == nil {
			t.Fatal("accepted wrong master password")
		}
		if err := s.UnlockVault(testMaster, false); err != nil {
			t.Fatal(err)
		}
		items, err := s.List()
		if err != nil || len(items) != 2 {
			t.Fatalf("migrated hosts: %d %v", len(items), err)
		}
		var gotPassword, gotKey bool
		for _, h := range items {
			data, err := s.credential(h)
			if err != nil {
				t.Fatal(err)
			}
			switch h.Auth {
			case AuthPassword:
				gotPassword = string(data) == password
			case AuthKey:
				key, err := ssh.ParsePrivateKey(data)
				gotKey = err == nil && ssh.FingerprintSHA256(key.PublicKey()) == h.KeyFingerprint
			}
			clear(data)
		}
		if !gotPassword || !gotKey {
			t.Fatal("missing migrated password or key")
		}
		return
	}

	source := t.TempDir()
	s := New(source)
	if err := s.UnlockVault(testMaster, true); err != nil {
		t.Fatal(err)
	}
	h := Host{User: "dev", Address: "password.example.test", Port: 22, Auth: AuthPassword}
	if _, err := s.SaveCredential(h, CredentialEdit{Action: "store", Secret: password}); err != nil {
		t.Fatal(err)
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	h.Address, h.Auth = "key.example.test", AuthKey
	if _, err := s.SaveCredential(h, CredentialEdit{Action: "store", PrivateKey: string(pem.EncodeToMemory(block))}); err != nil {
		t.Fatal(err)
	}
	s.LockVault()
	dir, err := os.MkdirTemp(os.Getenv("TERMIGO_TEST_VOLUME"), "Termigo 便携迁移-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := os.CopyFS(filepath.Join(dir, "data"), os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "portable.flag"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestPortableHandoff$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TERMIGO_TEST_RECEIVER=1", "APPDATA="+t.TempDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("open migrated profile: %v\n%s", err, output)
	}
	t.Logf("migrated from %s to %s", filepath.VolumeName(source), filepath.VolumeName(dir))
}
