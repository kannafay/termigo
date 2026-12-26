package files

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestLooksBinary(t *testing.T) {
	t.Parallel()

	// Valid UTF-8 text including Chinese, tabs, and newlines.
	if looksBinary([]byte("")) {
		t.Fatal("empty sample reported as binary")
	}
	if looksBinary([]byte("echo '你好世界'\n\tapt update\r\n")) {
		t.Fatal("valid UTF-8 shell script reported as binary")
	}

	// Prefix cut in the middle of a 3-byte UTF-8 rune ("中" = 0xe4 0xb8 0xad) must not false-positive.
	cut := append([]byte("hello "), 0xe4, 0xb8)
	if looksBinary(cut) {
		t.Fatal("truncated trailing UTF-8 rune reported as binary")
	}
	cutLead := append([]byte("hello "), 0xe4)
	if looksBinary(cutLead) {
		t.Fatal("truncated leading UTF-8 byte reported as binary")
	}

	// Real binaries (ELF, NUL bytes, non-UTF-8).
	for _, sample := range [][]byte{
		[]byte("\x7fELF\x02\x01\x01\x00"),
		[]byte("abc\x00def"),
		[]byte{0x01, 0x02, 0x03},
		[]byte{0xff, 0xfe, 'a', 'b', 'c', 'd'},
	} {
		if !looksBinary(sample) {
			t.Fatalf("binary sample %x was not detected", sample)
		}
	}
}

func TestValidateTextAndEncodeLimits(t *testing.T) {
	t.Parallel()

	if err := validateText([]byte("ok\n")); err != nil {
		t.Fatalf("unexpected error for valid text: %v", err)
	}
	if err := validateText(bytes.Repeat([]byte("a"), maxTextSize)); err != nil {
		t.Fatalf("exact 8 MiB text rejected: %v", err)
	}
	if err := validateText(bytes.Repeat([]byte("a"), maxTextSize+1)); !errors.Is(err, errTextTooLarge) {
		t.Fatalf("expected errTextTooLarge, got %v", err)
	}
	if err := validateText([]byte("\x7fELF" + strings.Repeat("a", maxTextSize))); !errors.Is(err, errTextEncoding) {
		t.Fatalf("expected errTextEncoding for oversized binary, got %v", err)
	}

	src := textSource{data: []byte(bom + "a\r\nb\r\n")}
	encoded, err := src.encode("first\nsecond\n")
	if err != nil {
		t.Fatalf("encode valid text: %v", err)
	}
	if string(encoded) != bom+"first\r\nsecond\r\n" {
		t.Fatalf("unexpected encoded output: %q", string(encoded))
	}
	if _, err := src.encode(strings.Repeat("a", maxTextSize+1)); !errors.Is(err, errTextTooLarge) {
		t.Fatalf("expected errTextTooLarge on encode, got %v", err)
	}
}
