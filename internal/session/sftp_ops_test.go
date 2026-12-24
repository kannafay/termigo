package session

import (
	"slices"
	"testing"
)

func TestRemoteArchiveAndSearchHelpers(t *testing.T) {
	t.Parallel()
	if archiveExtractKind("release.tar.gz") != "targz" || archiveExtractKind("pkg.TGZ") != "targz" {
		t.Fatal("targz detection failed")
	}
	if archiveExtractKind("bundle.zip") != "zip" || archiveExtractKind("plain.txt") != "" {
		t.Fatal("zip/plain detection failed")
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "bad\nname"} {
		if validRemoteEntryName(bad) {
			t.Errorf("accepted invalid entry name %q", bad)
		}
	}
	if buildFindPattern("nginx") != "*nginx*" || buildFindPattern("*.conf") != "*.conf" {
		t.Fatal("unexpected find pattern")
	}
	hits := parseRemoteSearchHits("/srv/app", "f\t./cmd/main.go\nd\t./cmd\n")
	want := []RemoteSearchHit{
		{Dir: "/srv/app/cmd", Name: "main.go", Kind: "file"},
		{Dir: "/srv/app", Name: "cmd", Kind: "directory"},
	}
	if !slices.Equal(hits, want) {
		t.Fatalf("hits = %+v, want %+v", hits, want)
	}
}
