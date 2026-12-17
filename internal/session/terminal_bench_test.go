package session

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"testing"
)

func TestTerminalOutputLifetime(t *testing.T) {
	term := newTerminal(nil, nil)
	var expected []string
	for i, size := range []int{1, 2, 3, 80, outputChunk - 1, outputChunk, outputChunk + 1} {
		data := bytes.Repeat([]byte{byte(i + 1)}, size)
		expected = append(expected, base64.StdEncoding.EncodeToString(data))
		_, _ = term.Write(data)
		clear(data)
	}
	for i, want := range expected {
		if <-term.out != want {
			t.Fatalf("corrupted queued chunk %d", i)
		}
	}
	close(term.cancel)
	_, _ = term.Write([]byte("late output"))
	if len(term.out) != 0 {
		t.Fatal("queued output after close")
	}
}

func BenchmarkTerminalOutput(b *testing.B) {
	for _, size := range []int{80, 32 << 10} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			t := newTerminal(nil, nil)
			data := make([]byte, size)
			b.SetBytes(int64(size))
			b.ReportAllocs()
			for b.Loop() {
				_, _ = t.Write(data)
				<-t.out
			}
		})
	}
}
