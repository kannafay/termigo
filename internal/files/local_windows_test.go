package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocal(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	child := filepath.Join(root, "空 目录")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ini"), []byte("ABC"), 0600); err != nil {
		t.Fatal(err)
	}
	dir, err := Local(t.Context(), root)
	if err != nil || dir.Path != root || dir.Parent != filepath.Dir(root) || len(dir.Entries) != 2 {
		t.Fatalf("listing: %+v, %v", dir, err)
	}
	file, folder := dir.Entries[0], dir.Entries[1]
	if file.Name != ".ini" || file.Kind != "file" || file.Size != 3 || file.Modified == 0 ||
		folder.Name != "空 目录" || folder.Kind != "directory" {
		t.Fatalf("entries: %+v", dir.Entries)
	}
	empty, err := Local(t.Context(), child)
	if err != nil || empty.Parent != root || len(empty.Entries) != 0 {
		t.Fatalf("empty: %+v, %v", empty, err)
	}
	for _, name := range []string{"relative", `\\invalid\share`, filepath.Join(root, "absent"), filepath.Join(root, ".ini")} {
		if _, err := Local(t.Context(), name); err == nil {
			t.Errorf("accepted invalid directory %q", name)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Local(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read: %v", err)
	}
}

func TestDriveNavigation(t *testing.T) {
	t.Parallel()
	vol := filepath.VolumeName(t.TempDir()) + `\`
	root, err := Local(t.Context(), vol)
	if err != nil || root.Parent != computer {
		t.Fatalf("root parent = %q, %v", root.Parent, err)
	}
	list, err := Local(t.Context(), root.Parent)
	if err != nil || list.Parent != "" {
		t.Fatalf("top: %+v, %v", list, err)
	}
	for _, drive := range list.Entries {
		if drive.Kind == "drive" && strings.EqualFold(drive.Name, vol) {
			return
		}
	}
	t.Fatalf("missing drive %s", vol)
}

func TestDesktopNavigation(t *testing.T) {
	t.Parallel()
	dir, err := Local(t.Context(), desktop)
	if err != nil {
		t.Fatalf("desktop: %v", err)
	}
	if !filepath.IsAbs(dir.Path) || len(filepath.VolumeName(dir.Path)) != 2 || dir.Parent == "" {
		t.Fatalf("unexpected desktop directory: %+v", dir)
	}
}
