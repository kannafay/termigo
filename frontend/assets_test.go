//go:build production

package frontend

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestEmbeddedAssets(t *testing.T) {
	dist := os.DirFS("dist")
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		t.Fatal(err)
	}
	server := application.AssetFileServerFS(Assets)
	count := 0
	err := fs.WalkDir(dist, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		want, err := fs.ReadFile(dist, name)
		if err != nil {
			return err
		}
		path := "/" + name
		if name == "index.html" {
			path = "/"
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK || !bytes.Equal(recorder.Body.Bytes(), want) {
			t.Errorf("%s: HTTP %d, got %d bytes, want %d", path, recorder.Code, recorder.Body.Len(), len(want))
		}
		count++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != len(Assets.File) {
		t.Fatalf("embedded %d assets, expected %d", len(Assets.File), count)
	}
	t.Logf("verified %d assets", count)
}
