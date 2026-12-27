//go:build windows

package host

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"os"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestPlaintextDefaultRevealAndEncryptionToggle(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	s.EnableAutoVault()
	s.EnablePlaintextDefault()

	var syncedModes []bool
	s.SetOnEncryptionChange(func(encrypted bool) error {
		syncedModes = append(syncedModes, encrypted)
		return nil
	})

	// 1. Fresh desktop profile defaults to plaintext storage.
	encrypted, err := s.CredentialEncryption()
	if err != nil || encrypted {
		t.Fatalf("expected plaintext default: encrypted=%v err=%v", encrypted, err)
	}

	// 2. Saving a password stores plaintext in hosts.json without creating vault.json.
	saved, err := s.SaveCredential(
		Host{User: "ops", Address: "10.0.0.10", Port: 22, Auth: AuthPassword},
		CredentialEdit{Action: "store", Secret: "plain-ssh-pass!"},
	)
	if err != nil || len(saved) != 1 || !saved[0].HasSecret {
		t.Fatalf("save plaintext password: %v", err)
	}
	passHost := saved[0]

	// Save a pasted private key in plaintext mode too.
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	pemKey := string(pem.EncodeToMemory(block))
	saved, err = s.SaveCredential(
		Host{User: "root", Address: "10.0.0.11", Port: 22, Auth: AuthKey},
		CredentialEdit{Action: "store", PrivateKey: pemKey},
	)
	if err != nil || len(saved) != 2 || !saved[1].HasSecret {
		t.Fatalf("save plaintext key: %v", err)
	}
	keyHost := saved[1]

	if _, err := os.Stat(s.vaultPath); !os.IsNotExist(err) {
		t.Fatalf("vault.json should not be created in plaintext mode: %v", err)
	}
	rawDisk := testFile(t, s.path)
	if !bytes.Contains(rawDisk, []byte("plain-ssh-pass!")) || bytes.Contains(rawDisk, []byte(`"sealed"`)) {
		t.Fatalf("expected plaintext hosts.json without sealed field: %s", rawDisk)
	}

	// List() must still omit secrets from the public host list payload.
	listed, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	publicJSON, _ := json.Marshal(listed)
	if bytes.Contains(publicJSON, []byte("plain-ssh-pass!")) || bytes.Contains(publicJSON, []byte("PRIVATE KEY")) {
		t.Fatal("List() leaked secret into public metadata")
	}

	// NeedsVault is false for plaintext records.
	if needs, err := s.NeedsVault(passHost.ID, keyHost.ID); err != nil || needs {
		t.Fatalf("NeedsVault in plaintext mode: needs=%v err=%v", needs, err)
	}

	// RevealPassword works for password hosts and rejects key hosts.
	gotPass, err := s.RevealPassword(passHost.ID)
	if err != nil || gotPass != "plain-ssh-pass!" {
		t.Fatalf("RevealPassword(plain): %q %v", gotPass, err)
	}
	if _, err := s.RevealPassword(keyHost.ID); err == nil {
		t.Fatal("RevealPassword should reject key host")
	}

	// Editing host port/user preserves plaintext password cleanly.
	passHost.Port = 56103
	updated, err := s.Save(passHost)
	if err != nil || updated[0].Port != 56103 || !updated[0].HasSecret {
		t.Fatalf("port update in plaintext mode: %v", err)
	}
	passHost = updated[0]
	if got, err := s.credential(passHost); err != nil || string(got) != "plain-ssh-pass!" {
		t.Fatalf("credential after port update: %q %v", got, err)
	}

	// Encrypted backup export & import work cleanly in plaintext mode without vault.json.
	sealedBackup, err := s.ExportEncryptedBackup("backup-passphrase-1", `{"groups":[],"preferences":{"theme":"dark","sidebar":"visible","sidebarWidth":240,"autoReconnect":false,"rememberConnections":true,"terminalAppearance":{"fontSize":13,"lineHeight":1.2,"cursorStyle":"bar","cursorBlink":true,"scrollback":3000},"shortcuts":{}},"snippets":[]}`)
	if err != nil {
		t.Fatalf("ExportEncryptedBackup from plaintext mode: %v", err)
	}
	otherDir := t.TempDir()
	other := New(otherDir)
	other.EnableAutoVault()
	other.EnablePlaintextDefault()
	imported, err := other.ImportEncryptedBackup(sealedBackup, "backup-passphrase-1")
	if err != nil || imported.Added != 2 || imported.Secrets != 2 {
		t.Fatalf("ImportEncryptedBackup into plaintext profile: %+v %v", imported, err)
	}
	if _, err := os.Stat(other.vaultPath); !os.IsNotExist(err) {
		t.Fatalf("plaintext import should not create vault.json: %v", err)
	}
	if !bytes.Contains(testFile(t, other.path), []byte("plain-ssh-pass!")) {
		t.Fatal("imported secret was not stored in plaintext in plaintext profile")
	}

	// 3. Switching encryption ON encrypts all existing secrets on disk.
	if err := s.SetCredentialEncryption(true); err != nil {
		t.Fatalf("SetCredentialEncryption(true): %v", err)
	}
	if enc, err := s.CredentialEncryption(); err != nil || !enc {
		t.Fatalf("expected encrypted mode after toggle: enc=%v err=%v", enc, err)
	}
	if len(syncedModes) != 1 || !syncedModes[0] {
		t.Fatalf("expected onEncryptionChange(true), got %v", syncedModes)
	}
	encDisk := testFile(t, s.path)
	if bytes.Contains(encDisk, []byte("plain-ssh-pass!")) || bytes.Contains(encDisk, []byte("PRIVATE KEY")) || !bytes.Contains(encDisk, []byte(`"sealed"`)) {
		t.Fatalf("hosts.json still contained plaintext after encryption toggle: %s", encDisk)
	}
	if needs, err := s.NeedsVault(passHost.ID); err != nil || !needs {
		t.Fatalf("NeedsVault in encrypted mode: needs=%v err=%v", needs, err)
	}

	// RevealPassword and credential still work after restart in encrypted mode.
	restarted := New(dir)
	restarted.EnableAutoVault()
	restarted.EnablePlaintextDefault()
	if enc, err := restarted.CredentialEncryption(); err != nil || !enc {
		t.Fatalf("encrypted mode not persisted across restart: enc=%v err=%v", enc, err)
	}
	if got, err := restarted.RevealPassword(passHost.ID); err != nil || got != "plain-ssh-pass!" {
		t.Fatalf("RevealPassword(encrypted): %q %v", got, err)
	}
	if gotKey, err := restarted.credential(keyHost); err != nil {
		t.Fatalf("key credential after encrypt: %v", err)
	} else if signer, parseErr := ssh.ParsePrivateKey(gotKey); parseErr != nil || ssh.FingerprintSHA256(signer.PublicKey()) != keyHost.KeyFingerprint {
		t.Fatalf("key fingerprint mismatch after encrypt: %v", parseErr)
	}

	// 4. Switching encryption OFF decrypts everything back to plaintext on disk.
	if err := restarted.SetCredentialEncryption(false); err != nil {
		t.Fatalf("SetCredentialEncryption(false): %v", err)
	}
	if enc, err := restarted.CredentialEncryption(); err != nil || enc {
		t.Fatalf("expected plaintext mode after turning encryption off: enc=%v err=%v", enc, err)
	}
	plainDisk := testFile(t, restarted.path)
	if !bytes.Contains(plainDisk, []byte("plain-ssh-pass!")) || bytes.Contains(plainDisk, []byte(`"sealed"`)) {
		t.Fatalf("expected decrypted plaintext hosts.json: %s", plainDisk)
	}
	if got, err := restarted.RevealPassword(passHost.ID); err != nil || got != "plain-ssh-pass!" {
		t.Fatalf("RevealPassword after decrypt: %q %v", got, err)
	}
	if gotKey, err := restarted.credential(keyHost); err != nil {
		t.Fatalf("key credential after decrypt: %v", err)
	} else if signer, parseErr := ssh.ParsePrivateKey(gotKey); parseErr != nil || ssh.FingerprintSHA256(signer.PublicKey()) != keyHost.KeyFingerprint {
		t.Fatalf("key fingerprint mismatch after decrypt: %v", parseErr)
	}

	// 5. Existing encrypted profile without security.json still reports encrypted=true.
	if err := restarted.SetCredentialEncryption(true); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(restarted.securityPath); err != nil {
		t.Fatal(err)
	}
	upgraded := New(dir)
	upgraded.EnableAutoVault()
	upgraded.EnablePlaintextDefault()
	if enc, err := upgraded.CredentialEncryption(); err != nil || !enc {
		t.Fatalf("existing sealed profile without security.json should report encrypted=true: enc=%v err=%v", enc, err)
	}

	// 6. ResetAll clears security.json and restores plaintext default.
	if err := upgraded.ResetAll(); err != nil {
		t.Fatal(err)
	}
	if enc, err := upgraded.CredentialEncryption(); err != nil || enc {
		t.Fatalf("expected plaintext default after ResetAll: enc=%v err=%v", enc, err)
	}
}
