package host

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestSSHKeyVaultLifecycleAndHostBinding(t *testing.T) {
	dir := t.TempDir()
	svc := New(dir)
	svc.EnablePlaintextDefault()

	// Generate Ed25519 key in plaintext mode.
	edKey, err := svc.GenerateSSHKey(GenerateSSHKeyRequest{
		Name:      "Prod Ed25519",
		Algorithm: SSHKeyAlgEd25519,
		Comment:   "ops@termigo",
	})
	if err != nil {
		t.Fatalf("GenerateSSHKey ed25519 failed: %v", err)
	}
	if edKey.Algorithm != "Ed25519" || !strings.HasPrefix(edKey.Fingerprint, "SHA256:") || !strings.HasPrefix(edKey.PublicKey, "ssh-ed25519 ") {
		t.Fatalf("unexpected generated key: %+v", edKey)
	}
	if edKey.Encrypted {
		t.Fatal("expected plaintext key when plaintextDefault is enabled")
	}

	// Import an encrypted PEM private key with passphrase.
	_, rawPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encBlock, err := ssh.MarshalPrivateKeyWithPassphrase(rawPriv, "imported", []byte("passphrase123"))
	if err != nil {
		t.Fatal(err)
	}
	imported, err := svc.ImportSSHKey(ImportSSHKeyRequest{
		Name:       "Imported Key",
		PrivateKey: string(pem.EncodeToMemory(encBlock)),
		Passphrase: "passphrase123",
	})
	if err != nil {
		t.Fatalf("ImportSSHKey failed: %v", err)
	}
	if imported.Algorithm != "Ed25519" {
		t.Fatalf("unexpected imported key: %+v", imported)
	}

	// Bind a host to the managed key and verify delete protection + auth signer.
	hosts, err := svc.Save(Host{
		Name:    "App Server",
		Address: "10.0.0.5",
		Port:    22,
		User:    "deploy",
		Auth:    AuthKey,
		KeyID:   edKey.ID,
	})
	if err != nil {
		t.Fatalf("Save host with KeyID failed: %v", err)
	}
	if hosts[0].KeyID != edKey.ID || !hosts[0].UsesStoredCredential() || hosts[0].HasSecret {
		t.Fatalf("unexpected host state: %+v", hosts[0])
	}

	keys, err := svc.ListSSHKeys()
	if err != nil || len(keys) != 2 {
		t.Fatalf("ListSSHKeys failed: len=%d err=%v", len(keys), err)
	}
	if keys[0].UsedBy != 1 {
		t.Fatalf("expected UsedBy=1, got %d", keys[0].UsedBy)
	}
	if _, err := svc.DeleteSSHKey(edKey.ID); err == nil {
		t.Fatal("expected DeleteSSHKey to fail while referenced by a host")
	}

	// Verify signer works in plaintext mode.
	signer, err := svc.sshKeySigner(edKey.ID)
	if err != nil || ssh.FingerprintSHA256(signer.PublicKey()) != edKey.Fingerprint {
		t.Fatalf("sshKeySigner plaintext failed: %v", err)
	}

	// Switch to encrypted mode: keys.json must encrypt in lockstep and NeedsVault must report true.
	if err := svc.UnlockVault("masterpass123", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetCredentialEncryption(true); err != nil {
		t.Fatalf("SetCredentialEncryption(true) failed: %v", err)
	}
	needs, err := svc.NeedsVault(hosts[0].ID)
	if err != nil || !needs {
		t.Fatalf("expected NeedsVault=true for host referencing encrypted SSH key, got %v err=%v", needs, err)
	}
	keys, err = svc.ListSSHKeys()
	if err != nil || !keys[0].Encrypted || !keys[1].Encrypted {
		t.Fatalf("expected all keys encrypted after toggle: %+v", keys)
	}
	signer, err = svc.sshKeySigner(edKey.ID)
	if err != nil || ssh.FingerprintSHA256(signer.PublicKey()) != edKey.Fingerprint {
		t.Fatalf("sshKeySigner encrypted failed: %v", err)
	}

	// Switch back to plaintext and delete unused imported key.
	if err := svc.SetCredentialEncryption(false); err != nil {
		t.Fatalf("SetCredentialEncryption(false) failed: %v", err)
	}
	keys, err = svc.DeleteSSHKey(imported.ID)
	if err != nil || len(keys) != 1 {
		t.Fatalf("DeleteSSHKey unused failed: len=%d err=%v", len(keys), err)
	}

	// Rename remaining key.
	keys, err = svc.RenameSSHKey(edKey.ID, "Renamed Key")
	if err != nil || keys[0].Name != "Renamed Key" {
		t.Fatalf("RenameSSHKey failed: %+v err=%v", keys, err)
	}
}

func TestScanLocalSSHKeysAndExport(t *testing.T) {
	dir := t.TempDir()
	svc := New(dir)
	svc.EnablePlaintextDefault()

	key, err := svc.GenerateSSHKey(GenerateSSHKeyRequest{
		Name:      "Deploy Key",
		Algorithm: SSHKeyAlgEd25519,
		Comment:   "deploy@termigo",
	})
	if err != nil {
		t.Fatal(err)
	}

	sshDir := filepath.Join(dir, "dotssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	pubOut := filepath.Join(sshDir, "id_deploy.pub")
	privOut := filepath.Join(sshDir, "id_deploy")
	encOut := filepath.Join(sshDir, "id_encrypted")

	if err := svc.ExportSSHKey(ExportSSHKeyRequest{ID: key.ID, Kind: "public", Path: pubOut}); err != nil {
		t.Fatalf("ExportSSHKey public failed: %v", err)
	}
	if err := svc.ExportSSHKey(ExportSSHKeyRequest{ID: key.ID, Kind: "private", Path: privOut}); err != nil {
		t.Fatalf("ExportSSHKey private failed: %v", err)
	}
	if err := svc.ExportSSHKey(ExportSSHKeyRequest{ID: key.ID, Kind: "private", Path: encOut, Passphrase: "exportpass!"}); err != nil {
		t.Fatalf("ExportSSHKey encrypted private failed: %v", err)
	}

	// Verify exported public key and passphrase-protected private key parse cleanly.
	pubBytes, err := os.ReadFile(pubOut)
	if err != nil || strings.TrimSpace(string(pubBytes)) != key.PublicKey {
		t.Fatalf("exported public key mismatch: %q vs %q", string(pubBytes), key.PublicKey)
	}
	encBytes, err := os.ReadFile(encOut)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ssh.ParseRawPrivateKeyWithPassphrase(encBytes, []byte("exportpass!")); err != nil {
		t.Fatalf("exported passphrase-protected key failed to parse: %v", err)
	}

	// Add non-key files that scanSSHDir must ignore plus a sibling .pub for the encrypted key.
	_ = os.WriteFile(filepath.Join(sshDir, "config"), []byte("Host foo\n"), 0600)
	_ = os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte("example.com ssh-ed25519 AAAA\n"), 0600)
	_ = os.WriteFile(encOut+".pub", pubBytes, 0644)

	candidates, err := scanSSHDir(sshDir, map[string]bool{key.Fingerprint: true})
	if err != nil {
		t.Fatalf("scanSSHDir failed: %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("expected 2 key candidates, got %d: %+v", len(candidates), candidates)
	}
	for _, c := range candidates {
		if !c.Imported {
			t.Fatalf("expected candidate %s marked imported", c.Name)
		}
		if c.Name == "id_encrypted" && (!c.Encrypted || c.Fingerprint != key.Fingerprint) {
			t.Fatalf("unexpected encrypted candidate: %+v", c)
		}
	}
}
