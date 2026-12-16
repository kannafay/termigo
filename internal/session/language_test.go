package session

import (
	"bufio"
	"fmt"
	"strings"
	"testing"
)

func TestLanguageCommand(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, server, command string
	}{
		{"go", "gopls", "gopls"},
		{"python", "pyright-langserver", "pyright-langserver --stdio"},
		{"typescript", "typescript-language-server", "typescript-language-server --stdio"},
		{"options", "gopls -v", ""},
		{"shell", "gopls; exit", ""},
		{"absolute", "/tmp/gopls", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := languageCommand(tc.server)
			if tc.command == "" {
				if err == nil || got != "" {
					t.Error("accepted unknown command", tc.server)
				}
				return
			}
			if err != nil || !strings.HasSuffix(got, "exec "+tc.command+"\n'") {
				t.Errorf("languageCommand() = %q, %v", got, err)
			}
		})
	}
}

func TestReadLanguageFrame(t *testing.T) {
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
			got, err := readLanguageFrame(reader)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Errorf("readLanguageFrame() = %q, %v", got, err)
			}
		})
	}
}
