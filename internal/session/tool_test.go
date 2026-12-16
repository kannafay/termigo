package session

import (
	"bufio"
	"fmt"
	"strings"
	"testing"
)

func TestToolCommand(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, server, command string
	}{
		{"go", "gopls", "gopls"},
		{"delve", "dlv", "dlv dap --listen=127.0.0.1:0"},
		{"python debugger", "debugpy", "python3 -I -m debugpy.adapter"},
		{"custom address", "dlv --listen=0.0.0.0:1234", ""},
		{"python", "pyright-langserver", "pyright-langserver --stdio"},
		{"typescript", "typescript-language-server", "typescript-language-server --stdio"},
		{"options", "gopls -v", ""},
		{"shell", "gopls; exit", ""},
		{"absolute", "/tmp/gopls", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := toolCommand(tc.server)
			if tc.command == "" {
				if err == nil || got != "" {
					t.Error("accepted unknown command", tc.server)
				}
				return
			}
			if err != nil || !strings.HasSuffix(got, "exec "+tc.command+"\n'") {
				t.Errorf("toolCommand() = %q, %v", got, err)
			}
		})
	}
}

func TestDelveAddress(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, line, want string }{
		{"local", "DAP server listening at: 127.0.0.1:53211\n", "127.0.0.1:53211"},
		{"non-local", "DAP server listening at: 192.0.2.1:1234", ""},
		{"hostname", "DAP server listening at: localhost:1234", ""},
		{"zero", "DAP server listening at: 127.0.0.1:0", ""},
		{"banner", "127.0.0.1:22", ""},
		{"trailing", "DAP server listening at: 127.0.0.1:1234 extra", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := delveAddress(tc.line)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("got %q %v", got, err)
			}
		})
	}
}

func TestReadToolFrame(t *testing.T) {
	t.Parallel()
	const body = `{"result":"世界🌏"}`
	frame := fmt.Sprintf("content-length: %d\r\nContent-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n%s", len(body), body)
	for _, tc := range []struct {
		name, input, want string
	}{
		{"utf8 byte length", frame, body},
		{"truncated", "Content-Length: 3\r\n\r\n{}", ""},
		{"oversized", "Content-Length: 16777217\r\n\r\n", ""},
		{"negative", "Content-Length: -1\r\n\r\n", ""},
		{"duplicate", "Content-Length: 2\r\n" + frame, ""},
		{"missing", "\r\n{}", ""},
		{"long header", strings.Repeat("X: 1\r\n", 1024) + frame, ""},
		{"invalid JSON", "Content-Length: 2\r\n\r\nxx", ""},
		{"invalid encoding", "Content-Length: 3\r\n\r\n\"\xff\"", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := bufio.NewReader(strings.NewReader(tc.input))
			got, err := readToolFrame(reader)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Errorf("readToolFrame() = %q, %v", got, err)
			}
		})
	}
}
