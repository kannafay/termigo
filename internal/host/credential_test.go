package host

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestPastedKey(t *testing.T) {
	dir := t.TempDir()
	book := New(dir)
	h := Host{Address: "qa.example.test", Port: 22, User: "dev", Auth: AuthKey}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "paste-only")
	if err != nil {
		t.Fatal(err)
	}
	key := strings.ReplaceAll(string(pem.EncodeToMemory(block)), "\n", "\r\n")
	edit := CredentialEdit{Action: "store", PrivateKey: "  \r\n" + key + " "}
	if _, err := book.SaveCredential(h, edit); !errors.Is(err, ErrLocked) {
		t.Fatal("stored before setup", err)
	}
	if err := book.UnlockVault(testMaster, true); err != nil {
		t.Fatal(err)
	}
	saved, err := book.SaveCredential(h, edit)
	if err != nil {
		t.Fatal(err)
	}
	h = saved[0]
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	if !h.HasSecret || h.KeyFingerprint != ssh.FingerprintSHA256(signer.PublicKey()) || h.IdentityFile != "" {
		t.Fatal("missing vault identity")
	}
	publicJSON, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	disk := testFile(t, book.path)
	for _, data := range [][]byte{publicJSON, disk} {
		if bytes.Contains(data, []byte("PRIVATE KEY")) || bytes.Contains(data, []byte("privateKey")) || bytes.Contains(data, []byte(strings.Split(key, "\r\n")[1])) {
			t.Fatal("key was exposed")
		}
	}
	if _, err := book.Save(h); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []CredentialEdit{
		{Action: "store", PrivateKey: "not a key"}, {Action: "store", PrivateKey: strings.Repeat(" ", maxIdentitySize) + key},
		{Action: "forget", PrivateKey: key}, {PrivateKey: key},
	} {
		if _, err := book.SaveCredential(h, invalid); err == nil {
			t.Fatal("invalid edit succeeded")
		}
	}
	mixed := h
	mixed.IdentityFile = "C:\\some\\key"
	if _, err := book.SaveCredential(mixed, edit); err == nil {
		t.Fatal("accepted two key sources")
	}
	mixed = h
	mixed.Auth = AuthPassword
	if _, err := book.SaveCredential(mixed, edit); err == nil {
		t.Fatal("accepted key as password")
	}
	book.LockVault()
	reopened := New(dir)
	if err := reopened.UnlockVault(testMaster, false); err != nil {
		t.Fatal(err)
	}
	data, err := reopened.credential(h)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(data)
	stored, err := ssh.ParsePrivateKey(data)
	if err != nil || !bytes.Equal(stored.PublicKey().Marshal(), signer.PublicKey().Marshal()) {
		t.Fatal("original key was not preserved")
	}
}
