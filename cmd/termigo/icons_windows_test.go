package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/kannafay/termigo/frontend"
)

func TestEmbeddedIcons(t *testing.T) {
	if _, err := os.Stat("termigo_windows_amd64.syso"); os.IsNotExist(err) {
		t.Skip("run build.ps1 test to generate Windows resources")
	}
	icons, err := frontend.LoadIcons()
	if err != nil {
		t.Fatal(err)
	}
	ico, err := os.ReadFile("../../build/windows/termigo.ico")
	if err != nil {
		t.Fatal(err)
	}
	if len(icons) != 19 || icons[512] != nil {
		t.Fatal("expected 19 native icons, excluding the workspace illustration")
	}
	handler := icons.Middleware(http.NotFoundHandler())
	for i := range 19 {
		entry := ico[6+16*i:]
		size := int(entry[0])
		if size == 0 {
			size = 256
		}
		offset := binary.LittleEndian.Uint32(entry[12:])
		length := binary.LittleEndian.Uint32(entry[8:])
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/icons/%d/termigo.png", size), nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Header().Get("Content-Type") != "image/png" || !bytes.Equal(res.Body.Bytes(), ico[offset:offset+length]) {
			t.Errorf("embedded %d px icon differs from the ICO", size)
		}
	}
}
