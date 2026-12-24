package host

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestEncryptedBackupCrossDeviceMigration(t *testing.T) {
	t.Parallel()
	// Device A: create vault and populate password host, imported key host, and jump chain.
	devA := New(t.TempDir())
	if err := devA.UnlockVault("device-a-master", true); err != nil {
		t.Fatal(err)
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pemBlock, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	pemText := string(pem.EncodeToMemory(pemBlock))

	items, err := devA.SaveCredential(
		Host{Name: "bastion", Address: "gw.test", Port: 22, User: "ops", Auth: AuthKey},
		CredentialEdit{Action: "store", PrivateKey: pemText},
	)
	if err != nil {
		t.Fatal(err)
	}
	bastion := items[0]
	items, err = devA.SaveCredential(
		Host{Name: "app", Address: "10.0.1.5", Port: 2222, User: "deploy", Auth: AuthPassword, JumpID: bastion.ID, StartupCommand: "cd /srv"},
		CredentialEdit{Action: "store", Secret: "top-secret-password"},
	)
	if err != nil {
		t.Fatal(err)
	}
	app := items[1]

	// Locked vault must refuse exporting secrets.
	devA.LockVault()
	if _, err := devA.ExportEncryptedBackup("backup-pass-123", `{"groups":["Prod"],"snippets":[]}`); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked, got %v", err)
	}
	if err := devA.UnlockVault("device-a-master", false); err != nil {
		t.Fatal(err)
	}

	const clientJSON = `{"groups":["Prod"],"snippets":[{"name":"Disk","command":"df -h"}]}`
	encrypted, err := devA.ExportEncryptedBackup("backup-pass-123", clientJSON)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encrypted, "top-secret-password") || strings.Contains(encrypted, "OPENSSH PRIVATE KEY") {
		t.Fatal("plaintext secret leaked into encrypted backup")
	}

	// Device B: preview succeeds before unlocking vault, wrong passphrase rejected.
	devB := New(t.TempDir())
	if _, err := devB.PreviewEncryptedBackup(encrypted, "wrong-pass-123"); err == nil {
		t.Fatal("accepted wrong passphrase")
	}
	preview, err := devB.PreviewEncryptedBackup(encrypted, "backup-pass-123")
	if err != nil || preview.Added != 2 || preview.Secrets != 2 || preview.Skipped != 0 || preview.ClientData != clientJSON {
		t.Fatalf("unexpected preview: %+v %v", preview, err)
	}
	// Applying secrets while Device B vault is locked must fail with ErrLocked.
	if _, err := devB.ImportEncryptedBackup(encrypted, "backup-pass-123"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked on device B, got %v", err)
	}
	// Unlock Device B with a completely different master password and import.
	if err := devB.UnlockVault("device-b-other-master", true); err != nil {
		t.Fatal(err)
	}
	imported, err := devB.ImportEncryptedBackup(encrypted, "backup-pass-123")
	if err != nil || imported.Added != 2 || imported.Secrets != 2 || len(imported.Hosts) != 2 {
		t.Fatalf("unexpected import: %+v %v", imported, err)
	}
	var gotBastion, gotApp Host
	for _, h := range imported.Hosts {
		if h.Name == "bastion" {
			gotBastion = h
		}
		if h.Name == "app" {
			gotApp = h
		}
	}
	if gotBastion.KeyFingerprint != bastion.KeyFingerprint || !gotBastion.HasSecret {
		t.Fatalf("bad imported bastion: %+v", gotBastion)
	}
	if !slices.Equal(gotApp.JumpChain(), []string{gotBastion.ID}) || gotApp.StartupCommand != app.StartupCommand {
		t.Fatalf("bad imported app: %+v", gotApp)
	}
	// Verify both re-sealed secrets actually decrypt under Device B's vault key!
	gotSecret, err := devB.credential(gotApp)
	if err != nil || string(gotSecret) != "top-secret-password" {
		t.Fatalf("password secret did not round-trip: %q %v", gotSecret, err)
	}
	gotKeyBytes, err := devB.credential(gotBastion)
	if err != nil || !strings.Contains(string(gotKeyBytes), "OPENSSH PRIVATE KEY") {
		t.Fatalf("key secret did not round-trip: %v", err)
	}

	// Re-importing skips both existing hosts.
	again, err := devB.ImportEncryptedBackup(encrypted, "backup-pass-123")
	if err != nil || again.Added != 0 || again.Skipped != 2 || again.Secrets != 0 {
		t.Fatalf("re-import: %+v %v", again, err)
	}
}
