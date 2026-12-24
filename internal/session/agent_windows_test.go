package session

import (
	"bytes"
	"errors"
	"io"
	"net"
	"slices"
	"testing"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func TestOpenSSHAgentForwardFlag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	svc := New(host.New(dir), dir)
	t.Cleanup(svc.Shutdown)

	h := host.Host{Address: "git.example.test", User: "dev", Port: 22}
	_, args, err := svc.command(&h, 0)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(args, "ForwardAgent=yes") {
		t.Fatalf("unexpected ForwardAgent=yes when disabled: %v", args)
	}
	h.AgentForward = true
	_, args, err = svc.command(&h, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(args, "ForwardAgent=yes") {
		t.Fatalf("missing ForwardAgent=yes when enabled: %v", args)
	}
}

func TestBuiltInAgentForwarding(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	book := host.New(dir)
	svc := New(book, dir)
	t.Cleanup(svc.Shutdown)

	if err := book.UnlockVault("temporary-test-only", true); err != nil {
		t.Fatal(err)
	}

	keyring := agent.NewKeyring()
	agentPriv, agentSigner := testKey(t)
	if err := keyring.Add(agent.AddedKey{PrivateKey: agentPriv, Comment: "termigo-agent-key"}); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	_, hostSigner := testKey(t)
	serverCfg := &ssh.ServerConfig{
		PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil },
	}
	serverCfg.AddHostKey(hostSigner)

	agentKeysCh := make(chan []byte, 1)
	serverErrCh := make(chan error, 1)
	go func() {
		raw, err := ln.Accept()
		if err != nil {
			serverErrCh <- err
			return
		}
		defer raw.Close()
		sc, chans, reqs, err := ssh.NewServerConn(raw, serverCfg)
		if err != nil {
			serverErrCh <- err
			return
		}
		defer sc.Close()
		go ssh.DiscardRequests(reqs)
		for nc := range chans {
			if nc.ChannelType() != "session" {
				_ = nc.Reject(ssh.UnknownChannelType, "unknown")
				continue
			}
			ch, sreqs, err := nc.Accept()
			if err != nil {
				serverErrCh <- err
				return
			}
			go func() {
				defer ch.Close()
				for req := range sreqs {
					switch req.Type {
					case "pty-req":
						_ = req.Reply(true, nil)
					case "auth-agent-req@openssh.com":
						_ = req.Reply(true, nil)
						ach, areqs, err := sc.OpenChannel("auth-agent@openssh.com", nil)
						if err != nil {
							serverErrCh <- err
							return
						}
						go ssh.DiscardRequests(areqs)
						keys, err := agent.NewClient(ach).List()
						_ = ach.Close()
						if err != nil {
							serverErrCh <- err
							return
						}
						if len(keys) > 0 {
							agentKeysCh <- keys[0].Blob
						}
					case "shell":
						_ = req.Reply(true, nil)
						_, _ = io.WriteString(ch, "AGENT_OK\r\n")
					default:
						_ = req.Reply(false, nil)
					}
				}
			}()
		}
	}()

	h := host.Host{
		Address:      "127.0.0.1",
		Port:         ln.Addr().(*net.TCPAddr).Port,
		User:         "tester",
		Auth:         host.AuthPassword,
		AgentForward: true,
	}
	saved, err := book.SaveCredential(h, host.CredentialEdit{Action: "store", Secret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	target := saved[0]
	fp := ssh.FingerprintSHA256(hostSigner.PublicKey())

	// Missing agent fails fast before starting shell.
	svc.dialAgent = func() (io.ReadWriteCloser, error) { return nil, errors.New("stopped") }
	if _, err := svc.Open(t.Context(), &target, 80, 24, Login{Confirmed: fp}); err == nil {
		t.Fatal("expected failure when local ssh agent is unavailable")
	}

	// Re-listen for the real agent forwarding handshake.
	ln2, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln2.Close()
	go func() {
		raw, err := ln2.Accept()
		if err != nil {
			serverErrCh <- err
			return
		}
		defer raw.Close()
		sc, chans, reqs, err := ssh.NewServerConn(raw, serverCfg)
		if err != nil {
			serverErrCh <- err
			return
		}
		defer sc.Close()
		go ssh.DiscardRequests(reqs)
		for nc := range chans {
			ch, sreqs, err := nc.Accept()
			if err != nil {
				return
			}
			go func() {
				defer ch.Close()
				for req := range sreqs {
					switch req.Type {
					case "pty-req":
						_ = req.Reply(true, nil)
					case "auth-agent-req@openssh.com":
						_ = req.Reply(true, nil)
						ach, areqs, err := sc.OpenChannel("auth-agent@openssh.com", nil)
						if err != nil {
							serverErrCh <- err
							return
						}
						go ssh.DiscardRequests(areqs)
						keys, err := agent.NewClient(ach).List()
						_ = ach.Close()
						if err != nil {
							serverErrCh <- err
							return
						}
						if len(keys) > 0 {
							agentKeysCh <- keys[0].Blob
						}
					case "shell":
						_ = req.Reply(true, nil)
						_, _ = io.WriteString(ch, "AGENT_OK\r\n")
					default:
						_ = req.Reply(false, nil)
					}
				}
			}()
		}
	}()

	target.Port = ln2.Addr().(*net.TCPAddr).Port
	saved, err = book.SaveCredential(target, host.CredentialEdit{Action: "store", Secret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	target = saved[0]
	svc.dialAgent = func() (io.ReadWriteCloser, error) {
		c, s := net.Pipe()
		go func() {
			defer s.Close()
			_ = agent.ServeAgent(keyring, s)
		}()
		return c, nil
	}

	opened, err := svc.Open(t.Context(), &target, 80, 24, Login{Confirmed: fp})
	if err != nil {
		t.Fatal(err)
	}
	readUntil(t, svc, opened.ID, "AGENT_OK")
	select {
	case gotBlob := <-agentKeysCh:
		if !bytes.Equal(gotBlob, agentSigner.PublicKey().Marshal()) {
			t.Fatal("forwarded agent returned mismatched key")
		}
	case err := <-serverErrCh:
		t.Fatalf("server agent error: %v", err)
	}
	svc.Close(opened.ID)
}
