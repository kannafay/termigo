package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testMaster = "test-only-主密码"

func testFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func requireVaultState(t *testing.T, s *Service, want string) {
	t.Helper()
	if got, err := s.VaultState(); err != nil || got != want {
		t.Fatalf("vault: %q %v, want %q", got, err, want)
	}
}

func TestVaultPortable(t *testing.T) {
	s := New(t.TempDir())
	requireVaultState(t, s, "new")
	h := Host{User: "dev", Address: "qa.example.test", Port: 22, Auth: AuthPassword}
	store := CredentialEdit{Action: "store", Secret: "  test-only-ssh-password  "}
	if _, err := s.SaveCredential(h, store); !errors.Is(err, ErrLocked) {
		t.Fatal("stored password before setup")
	}
	if err := s.UnlockVault("短密码", true); err == nil {
		t.Fatal("accepted a short master password")
	}
	if err := s.UnlockVault(testMaster, true); err != nil {
		t.Fatal(err)
	}
	requireVaultState(t, s, "open")
	original := testFile(t, s.vaultPath)
	if err := s.UnlockVault("second-password", true); err == nil || !bytes.Equal(original, testFile(t, s.vaultPath)) {
		t.Fatal("overwrote an existing vault")
	}
	hosts, err := s.SaveCredential(h, store)
	if err != nil || !hosts[0].HasSecret {
		t.Fatalf("store password: %v", err)
	}
	h = hosts[0]
	data := testFile(t, s.path)
	s.LockVault()
	requireVaultState(t, s, "locked")
	if _, err := s.credential(h); !errors.Is(err, ErrLocked) {
		t.Fatal("read while locked")
	}
	h.Name, h.Group, h.Favorite = "Dev", "Work", true
	if _, err := s.Save(h); err != nil {
		t.Fatal(err)
	}
	target := h
	target.Address = "other.example.test"
	if _, err := s.Save(target); !errors.Is(err, ErrLocked) {
		t.Fatalf("changed target while locked: got %v, want ErrLocked", err)
	}
	listed, err := s.List()
	if err != nil || !reflect.DeepEqual(listed[0], h) {
		t.Fatal("metadata update failed")
	}
	api, _ := json.Marshal(listed)
	if bytes.Contains(api, []byte("sealed")) {
		t.Fatal("ciphertext leaked through list")
	}
	for _, file := range [][]byte{api, original, data, testFile(t, s.path)} {
		if bytes.Contains(file, []byte("test-only-")) {
			t.Fatal("plaintext password exposed")
		}
	}
	copyDir := t.TempDir()
	other := New(copyDir)
	if err := os.WriteFile(other.path, testFile(t, s.path), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := other.VaultState(); err == nil {
		t.Fatal("offered fresh setup for a profile with a missing vault")
	}
	if err := other.UnlockVault(testMaster, true); err == nil {
		t.Fatal("created replacement vault with missing key")
	}
	if err := os.WriteFile(filepath.Join(copyDir, "vault.json"), original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := other.UnlockVault("wrong-password", false); err == nil {
		t.Fatal("unlocked with wrong password")
	}
	requireVaultState(t, other, "locked")
	if err := other.UnlockVault(testMaster, false); err != nil {
		t.Fatal(err)
	}
	if secret, err := other.credential(h); err != nil || string(secret) != store.Secret {
		t.Fatalf("could not decrypt after migration: %v", err)
	}
	if _, err := other.credential(target); err == nil {
		t.Fatal("read with forged endpoint")
	}
	// While unlocked, changing port/address/user with the same auth method re-seals the credential cleanly.
	rebound := h
	rebound.Port = 56103
	if hosts, err = other.Save(rebound); err != nil || !hosts[0].HasSecret || hosts[0].Port != 56103 {
		t.Fatalf("rebind port while unlocked: %v", err)
	}
	rebound = hosts[0]
	if secret, err := other.credential(rebound); err != nil || string(secret) != store.Secret {
		t.Fatalf("could not decrypt after port rebind: %v", err)
	}
	if _, err := other.credential(h); err == nil {
		t.Fatal("old port still decrypted after rebind")
	}
	wrongAuth := rebound
	wrongAuth.Auth = AuthKey
	if _, err := other.Save(wrongAuth); err == nil {
		t.Fatal("changed auth method without replacing secret")
	}
	h = rebound
	if hosts, err = other.SaveCredential(h, CredentialEdit{Action: "forget"}); err != nil || hosts[0].HasSecret || bytes.Contains(testFile(t, other.path), []byte("sealed")) {
		t.Fatal("failed to remove credential")
	}
	if _, err := other.SaveCredential(h, store); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Delete(h.ID); err != nil || bytes.Contains(testFile(t, other.path), []byte("sealed")) {
		t.Fatal("deleted host left a credential")
	}
}

func TestEncryptedDraftRecovery(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if err := s.UnlockVault(testMaster, true); err != nil {
		t.Fatal(err)
	}
	const draft = "test-only-本地草稿"
	sealed, err := s.SealDraft("one", draft)
	if err != nil || sealed == "" || sealed == draft {
		t.Fatal(err)
	}
	restored := New(dir)
	if _, err := restored.UnsealDraft("one", sealed); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
	if err := restored.UnlockVault(testMaster, false); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.UnsealDraft("two", sealed); !errors.Is(err, errDraft) {
		t.Fatal("wrong account accepted")
	}
	if _, err := restored.UnsealDraft("one", sealed[4:]); !errors.Is(err, errDraft) {
		t.Fatal("corrupt draft accepted")
	}
	if value, err := restored.UnsealDraft("one", sealed); err != nil || value != draft {
		t.Fatal("failed to recover")
	}
}

func TestVaultChangedWhileOpen(t *testing.T) {
	s, other := New(t.TempDir()), New(t.TempDir())
	for _, vault := range []*Service{s, other} {
		if err := vault.UnlockVault(testMaster, true); err != nil {
			t.Fatal(err)
		}
	}
	edit := CredentialEdit{Action: "store", Secret: "original"}
	list, err := s.SaveCredential(Host{User: "dev", Address: "localhost", Auth: AuthPassword, Port: 22}, edit)
	if err != nil {
		t.Fatal(err)
	}
	hosts, vault := testFile(t, s.path), testFile(t, s.vaultPath)
	for _, changed := range [][]byte{nil, []byte("{"), testFile(t, other.vaultPath), make([]byte, 4097)} {
		old := s.key
		if changed == nil {
			err = os.Remove(s.vaultPath)
		} else {
			err = os.WriteFile(s.vaultPath, changed, 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveCredential(list[0], CredentialEdit{Action: "store", Secret: "replacement"}); err == nil {
			t.Fatal("wrote using a stale vault")
		}
		if !bytes.Equal(hosts, testFile(t, s.path)) || s.key != nil || !bytes.Equal(old, make([]byte, 32)) {
			t.Fatal("changed the host file or retained the old key")
		}
		if err := os.WriteFile(s.vaultPath, vault, 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.UnlockVault(testMaster, false); err != nil {
			t.Fatal(err)
		}
		if p, err := s.credential(list[0]); err != nil || string(p) != edit.Secret {
			t.Fatal("could not recover original credentials")
		}
	}
	if err := os.Remove(s.vaultPath); err != nil {
		t.Fatal(err)
	}
	if _, err := s.credential(list[0]); err == nil || s.key != nil {
		t.Fatal("read with missing vault")
	}
}

func TestVaultTampering(t *testing.T) {
	s := New(t.TempDir())
	if err := s.UnlockVault(testMaster, true); err != nil {
		t.Fatal(err)
	}
	h := Host{User: "dev", Address: "localhost", Port: 22, Auth: AuthPassword}
	edit := CredentialEdit{Action: "store", Secret: "local-password"}
	for range 2 {
		if _, err := s.SaveCredential(h, edit); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(rows[0].Box, rows[1].Box) {
		t.Fatal("identical ciphertext")
	}
	rows[0].Box = rows[1].Box
	rows[1].User = "other"
	if err := s.persist(rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := s.credential(r.Host); err == nil {
			t.Fatal("tampered record was accepted")
		}
	}
	s.LockVault()
	var v envelope
	if err := json.Unmarshal(testFile(t, s.vaultPath), &v); err != nil {
		t.Fatal(err)
	}
	v.Wrapped[0] ^= 1
	raw, _ := json.Marshal(v)
	if err := os.WriteFile(s.vaultPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.UnlockVault(testMaster, false); err == nil {
		t.Fatal("tampered vault opened")
	}
	requireVaultState(t, s, "locked")
}
