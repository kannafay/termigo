package files

import "testing"

func TestBuildDirectoryDiff(t *testing.T) {
	local := []dirSnapshotEntry{
		{name: "same.txt", kind: "file", size: 100, modTime: 1000},
		{name: "newer-local.txt", kind: "file", size: 120, modTime: 1010},
		{name: "newer-remote.txt", kind: "file", size: 90, modTime: 1000},
		{name: "diff-size.txt", kind: "file", size: 200, modTime: 1000},
		{name: "only-local.txt", kind: "file", size: 50, modTime: 1000},
		{name: ".termigo-resume-abc.part", kind: "file", size: 10, modTime: 1000},
	}
	remote := []dirSnapshotEntry{
		{name: "same.txt", kind: "file", size: 100, modTime: 1001}, // within 2s tolerance
		{name: "newer-local.txt", kind: "file", size: 100, modTime: 1000},
		{name: "newer-remote.txt", kind: "file", size: 140, modTime: 1020},
		{name: "diff-size.txt", kind: "file", size: 180, modTime: 1000},
		{name: "only-remote.txt", kind: "file", size: 70, modTime: 1000},
	}

	diff := buildDirectoryDiff(`C:\work`, "/srv/work", local, remote)
	if diff.LocalOnly != 1 || diff.RemoteOnly != 1 || diff.Modified != 3 || diff.Same != 1 {
		t.Fatalf("unexpected counts: %+v", diff)
	}
	if len(diff.Items) != 6 {
		t.Fatalf("expected staging .part file excluded (6 items), got %d", len(diff.Items))
	}
	statusByName := map[string]string{}
	for _, item := range diff.Items {
		statusByName[item.Name] = item.Status
	}
	want := map[string]string{
		"same.txt":         DiffSame,
		"newer-local.txt":  DiffLocalNewer,
		"newer-remote.txt": DiffRemoteNewer,
		"diff-size.txt":    DiffDifferent,
		"only-local.txt":   DiffLocalOnly,
		"only-remote.txt":  DiffRemoteOnly,
	}
	for name, expected := range want {
		if statusByName[name] != expected {
			t.Fatalf("%s: got %q, want %q", name, statusByName[name], expected)
		}
	}
	// Differences must sort ahead of identical items.
	if diff.Items[len(diff.Items)-1].Status != DiffSame {
		t.Fatalf("expected identical item sorted last, got %+v", diff.Items[len(diff.Items)-1])
	}
}
