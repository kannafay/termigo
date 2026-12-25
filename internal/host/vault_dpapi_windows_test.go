//go:build windows

package host

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestAutoVaultDPAPILifecycleAndLegacyMigration(t *testing.T) {
	// 1. Fresh profile auto-creates a DPAPI vault with no master password prompt.
	dir := t.TempDir()
	s := New(dir)
	s.EnableAutoVault()
	requireVaultState(t, s, "open")

	h := Host{User: "ops", Address: "10.0.0.5", Port: 22, Auth: AuthPassword}
	saved, err := s.SaveCredential(h, CredentialEdit{Action: "store", Secret: "dpapi-secret-value"})
	if err != nil || !saved[0].HasSecret {
		t.Fatalf("save with auto-vault: %v", err)
	}
	h = saved[0]
	vaultBytes := testFile(t, s.vaultPath)
	var env envelope
	if err := json.Unmarshal(vaultBytes, &env); err != nil || env.Version != vaultVersionDPAPI || len(env.Salt) != 0 {
		t.Fatalf("unexpected DPAPI envelope: %s %v", vaultBytes, err)
	}
	if bytes.Contains(vaultBytes, []byte("dpapi-secret-value")) || bytes.Contains(testFile(t, s.path), []byte("dpapi-secret-value")) {
		t.Fatal("plaintext secret leaked to disk")
	}
	sealedDraft, err := s.SealDraft("ops@10.0.0.5:/etc/hosts", "draft-body")
	if err != nil {
		t.Fatal(err)
	}

	// 2. Restarting opens automatically via DPAPI and re-seals port edits with zero prompts.
	restarted := New(dir)
	restarted.EnableAutoVault()
	requireVaultState(t, restarted, "open")
	secret, err := restarted.credential(h)
	if err != nil || string(secret) != "dpapi-secret-value" {
		t.Fatalf("decrypt after restart: %q %v", secret, err)
	}
	clear(secret)
	draft, err := restarted.UnsealDraft("ops@10.0.0.5:/etc/hosts", sealedDraft)
	if err != nil || draft != "draft-body" {
		t.Fatalf("unseal draft after restart: %q %v", draft, err)
	}
	h.Port = 56103
	updated, err := restarted.Save(h)
	if err != nil || updated[0].Port != 56103 {
		t.Fatalf("rebind port after restart: %v", err)
	}
	secret, err = restarted.credential(updated[0])
	if err != nil || string(secret) != "dpapi-secret-value" {
		t.Fatalf("decrypt after port edit: %q %v", secret, err)
	}
	clear(secret)

	// 3. Missing vault.json with existing secrets must fail instead of silently replacing the key.
	if err := os.Remove(restarted.vaultPath); err != nil {
		t.Fatal(err)
	}
	missing := New(dir)
	missing.EnableAutoVault()
	if _, err := missing.VaultState(); err == nil {
		t.Fatal("created blank DPAPI vault over existing encrypted secrets")
	}

	// 4. Legacy password-protected vault migrates to DPAPI upon one final unlock.
	legacyDir := t.TempDir()
	legacy := New(legacyDir)
	if err := legacy.UnlockVault(testMaster, true); err != nil {
		t.Fatal(err)
	}
	legacySaved, err := legacy.SaveCredential(
		Host{User: "root", Address: "104.233.234.81", Port: 56103, Auth: AuthPassword},
		CredentialEdit{Action: "store", Secret: "legacy-ssh-pass"},
	)
	if err != nil {
		t.Fatal(err)
	}
	legacy.LockVault()

	migrating := New(legacyDir)
	migrating.EnableAutoVault()
	requireVaultState(t, migrating, "locked")
	if err := migrating.UnlockVault(testMaster, false); err != nil {
		t.Fatalf("unlock legacy vault for migration: %v", err)
	}
	migratedBytes := testFile(t, migrating.vaultPath)
	var migratedEnv envelope
	if err := json.Unmarshal(migratedBytes, &migratedEnv); err != nil || migratedEnv.Version != vaultVersionDPAPI {
		t.Fatalf("legacy vault was not migrated to DPAPI: %s %v", migratedBytes, err)
	}

	// Next restart requires no master password at all and preserves the original credential!
	afterMigration := New(legacyDir)
	afterMigration.EnableAutoVault()
	requireVaultState(t, afterMigration, "open")
	got, err := afterMigration.credential(legacySaved[0])
	if err != nil || string(got) != "legacy-ssh-pass" {
		t.Fatalf("credential lost after DPAPI migration: %q %v", got, err)
	}
	clear(got)
}
