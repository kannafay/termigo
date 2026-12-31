package session

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestCanonicalAuthorizedKey(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))

	got, err := canonicalAuthorizedKey(raw + " alice@termigo\n")
	if err != nil {
		t.Fatalf("canonicalAuthorizedKey failed: %v", err)
	}
	if got != raw+" alice@termigo" {
		t.Fatalf("got %q, want %q", got, raw+" alice@termigo")
	}

	// Injection attempt with newline in comment must not emit multiple lines.
	gotInjected, err := canonicalAuthorizedKey(raw + " safe\nssh-ed25519 fake")
	if err != nil {
		t.Fatalf("canonicalAuthorizedKey unexpected err: %v", err)
	}
	if strings.ContainsAny(gotInjected, "\r\n") {
		t.Fatalf("canonicalAuthorizedKey leaked newline: %q", gotInjected)
	}

	if _, err := canonicalAuthorizedKey("not-a-valid-key"); err == nil {
		t.Fatal("expected error for invalid public key")
	}
}
