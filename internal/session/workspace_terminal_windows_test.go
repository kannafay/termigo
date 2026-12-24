package session

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestOpenWorkspaceTerminalReusesSFTPTransport(t *testing.T) {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	_, hostKey := testKey(t)
	serverCfg := &ssh.ServerConfig{NoClientAuth: true}
	serverCfg.AddHostKey(hostKey)

	shellDone := make(chan string, 1)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(10 * time.Second))
				conn, chans, reqs, err := ssh.NewServerConn(c, serverCfg)
				if err != nil {
					return
				}
				defer conn.Close()
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					if ch.ChannelType() != "session" {
						_ = ch.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					stream, creqs, err := ch.Accept()
					if err != nil {
						continue
					}
					go func(stream ssh.Channel, creqs <-chan *ssh.Request) {
						defer stream.Close()
						for req := range creqs {
							switch req.Type {
							case "subsystem":
								if len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp" {
									_ = req.Reply(true, nil)
									srv, err := sftp.NewServer(stream)
									if err == nil {
										_ = srv.Serve()
									}
									return
								}
								_ = req.Reply(false, nil)
							case "pty-req", "window-change":
								_ = req.Reply(true, nil)
							case "shell":
								_ = req.Reply(true, nil)
								_, _ = io.WriteString(stream, "WORKSPACE-SHELL-READY\r\n")
								buf := make([]byte, 64)
								n, _ := stream.Read(buf)
								shellDone <- string(buf[:n])
								return
							default:
								_ = req.Reply(false, nil)
							}
						}
					}(stream, creqs)
				}
			}(c)
		}
	}()

	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()

	target := host.Host{Address: "127.0.0.1", User: "dev", Port: l.Addr().(*net.TCPAddr).Port}
	r, err := s.OpenSFTP(t.Context(), target, Login{})
	if err != nil || r.Step != "trust" {
		t.Fatalf("expected trust step, got %+v %v", r, err)
	}
	r, err = s.OpenSFTP(t.Context(), target, Login{Confirmed: r.Fingerprint})
	if err != nil || r.ID == "" {
		t.Fatalf("open SFTP failed: %+v %v", r, err)
	}
	sftpID := r.ID

	termID, err := s.OpenWorkspaceTerminal(t.Context(), sftpID, 100, 30)
	if err != nil || termID == "" {
		t.Fatalf("OpenWorkspaceTerminal failed: %q %v", termID, err)
	}
	readUntil(t, s, termID, "WORKSPACE-SHELL-READY")
	if err := s.Resize(termID, 120, 40); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(termID, "pwd\r"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-shellDone:
		if got != "pwd\r" {
			t.Fatalf("shell input = %q, want pwd\\r", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for shell input")
	}
	// Closing the integrated terminal must leave the parent SFTP session alive.
	s.Close(termID)
	if _, err := s.RemoteDirectory(t.Context(), sftpID, ""); err != nil {
		t.Fatalf("parent SFTP session died after closing workspace terminal: %v", err)
	}
	s.Close(sftpID)
}
