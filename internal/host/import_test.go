package host

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestImportHosts(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	if err := s.UnlockVault(testMaster, true); err != nil {
		t.Fatal(err)
	}
	saved, err := s.SaveCredential(Host{Address: "gateway.test", Port: 22, User: "dev", Auth: AuthPassword},
		CredentialEdit{Action: "store", Secret: "example"})
	if err != nil {
		t.Fatal(err)
	}
	s.LockVault()
	before := testFile(t, s.path)
	original, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	gateway := saved[0]
	gateway.ID = "jump"
	gateway.HasSecret = false
	gateway.Favorite = true
	child := Host{ID: saved[0].ID, Address: "target.test", Port: 22, User: "qa", JumpID: "jump", Group: "Example", Favorite: true, Auth: AuthKey,
		Forwards: []Forward{{Direction: ForwardLocal, ListenPort: 18080, Address: "localhost", Port: 80}}}
	data, err := json.Marshal([]Host{child, gateway})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := s.ImportHosts(string(data), false)
	if err != nil || preview.Added != 1 || preview.Skipped != 1 || preview.Keys != 1 || !bytes.Equal(before, testFile(t, s.path)) {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	added, err := s.ImportHosts(string(data), true)
	if err != nil || len(added.Hosts) != 2 {
		t.Fatalf("merge: %+v %v", added, err)
	}
	items, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	if !items[0].HasSecret || items[0].Favorite || !bytes.Equal(items[0].Box, original[0].Box) {
		t.Fatal("changed original record")
	}
	h := items[1]
	if h.JumpID != saved[0].ID || h.ID == child.ID || h.HasSecret || h.Auth != AuthPassword || !h.Favorite || h.Group != "Example" || len(h.Forwards) != 1 {
		t.Fatalf("bad imported host: %+v", h.Host)
	}
	again, err := s.ImportHosts(string(data), true)
	if err != nil || again.Added != 0 || again.Skipped != 2 {
		t.Fatalf("reimport: %+v %v", again, err)
	}

	// Multi-hop chain import with remapping across existing + newly added hops.
	hop2 := Host{ID: "hop2", Address: "hop2.test", Port: 22, User: "ops"}
	chained := Host{ID: "deep", Address: "deep.test", Port: 22, User: "app", JumpID: "jump", JumpIDs: []string{"jump", "hop2"}}
	chainData, err := json.Marshal([]Host{chained, hop2, gateway})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := s.ImportHosts(string(chainData), true)
	if err != nil || merged.Added != 2 || merged.Skipped != 1 {
		t.Fatalf("multi-hop import: %+v %v", merged, err)
	}
	var importedDeep, importedHop2 Host
	for _, item := range merged.Hosts {
		if item.Address == "deep.test" {
			importedDeep = item
		}
		if item.Address == "hop2.test" {
			importedHop2 = item
		}
	}
	if importedDeep.JumpID != saved[0].ID || len(importedDeep.JumpIDs) != 2 || importedDeep.JumpIDs[1] != importedHop2.ID {
		t.Fatalf("bad multi-hop import remap: %+v (hop2=%s)", importedDeep, importedHop2.ID)
	}
}

func TestImportHostsInvalidBatch(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	if _, err := s.Save(Host{Address: "local.test", User: "test", Port: 22}); err != nil {
		t.Fatal(err)
	}
	before := testFile(t, s.path)
	for _, tc := range []struct{ name, extra string }{
		{"foreign key path", `"identityFile":"C:\\secret"`},
		{"credential", `"hasSecret":true`},
		{"unknown field", `"sealed":"example"`},
		{"missing jump", `"jumpId":"missing"`},
		{"self jump", `"jumpId":"second"`},
		{"duplicate jump chain", `"jumpId":"first","jumpIds":["first","first"]`},
		{"invalid forward", `"forwards":[{}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := `[{"id":"first","address":"first.test","user":"dev","port":22},{"id":"second","address":"second.test","user":"dev","port":22,` + tc.extra + ` }]`
			if _, err := s.ImportHosts(data, true); err == nil {
				t.Fatal("accepted invalid record")
			}
			if !bytes.Equal(before, testFile(t, s.path)) {
				t.Fatal("partial write")
			}
		})
	}
	t.Run("jump cycle", func(t *testing.T) {
		data := `[{"id":"first","address":"first.test","user":"dev","port":22,"jumpId":"second"},{"id":"second","address":"second.test","user":"dev","port":22,"jumpId":"first"}]`
		if _, err := s.ImportHosts(data, true); err == nil {
			t.Fatal("accepted jump cycle")
		}
		if !bytes.Equal(before, testFile(t, s.path)) {
			t.Fatal("partial write")
		}
	})
}
