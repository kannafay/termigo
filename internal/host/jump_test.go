package host

import (
	"fmt"
	"slices"
	"testing"
)

func TestJumpReferences(t *testing.T) {
	s := New(t.TempDir())
	add := func(address string, jumpIDs ...string) Host {
		t.Helper()
		h := Host{Address: address, User: "dev", Port: 22}
		if len(jumpIDs) == 1 {
			h.JumpID = jumpIDs[0]
		} else if len(jumpIDs) > 1 {
			h.JumpIDs = jumpIDs
		}
		items, err := s.Save(h)
		if err != nil {
			t.Fatal(err)
		}
		return items[len(items)-1]
	}

	hop1 := add("hop1.test")
	hop2 := add("hop2.test")
	target := add("target.test", hop1.ID, hop2.ID)
	if target.JumpID != hop1.ID || !slices.Equal(target.JumpIDs, []string{hop1.ID, hop2.ID}) {
		t.Fatalf("unexpected explicit chain: %+v", target)
	}
	resolved, err := s.ResolveJumpChain(target)
	if err != nil || len(resolved) != 2 || resolved[0].ID != hop1.ID || resolved[1].ID != hop2.ID {
		t.Fatalf("unexpected resolved chain: %+v %v", resolved, err)
	}

	// Nested jump chain: hop3 -> hop1, nested -> hop3 resolves to [hop1, hop3].
	hop3 := add("hop3.test", hop1.ID)
	if hop3.JumpID != hop1.ID || hop3.JumpIDs != nil {
		t.Fatalf("single hop should canonicalize to JumpID only: %+v", hop3)
	}
	nested := add("nested.test", hop3.ID)
	resolved, err = s.ResolveJumpChain(nested)
	if err != nil || len(resolved) != 2 || resolved[0].ID != hop1.ID || resolved[1].ID != hop3.ID {
		t.Fatalf("unexpected nested resolved chain: %+v %v", resolved, err)
	}

	// Reject invalid references, cycles, duplicates, and proxy+jump combination.
	for _, tc := range []struct {
		name string
		host Host
	}{
		{"missing hop", Host{ID: target.ID, Address: target.Address, User: target.User, Port: 22, JumpID: "missing"}},
		{"self jump", Host{ID: target.ID, Address: target.Address, User: target.User, Port: 22, JumpID: target.ID}},
		{"duplicate hop", Host{ID: target.ID, Address: target.Address, User: target.User, Port: 22, JumpIDs: []string{hop1.ID, hop1.ID}}},
		{"direct cycle", Host{ID: hop1.ID, Address: hop1.Address, User: hop1.User, Port: 22, JumpID: hop3.ID}},
		{"indirect cycle", Host{ID: hop1.ID, Address: hop1.Address, User: hop1.User, Port: 22, JumpID: nested.ID}},
		{"expanded duplicate", Host{ID: target.ID, Address: target.Address, User: target.User, Port: 22, JumpIDs: []string{hop3.ID, hop1.ID}}},
		{"mismatched jumpId", Host{ID: target.ID, Address: target.Address, User: target.User, Port: 22, JumpID: hop2.ID, JumpIDs: []string{hop1.ID, hop2.ID}}},
		{"proxy with jump", Host{ID: target.ID, Address: target.Address, User: target.User, Port: 22, JumpIDs: []string{hop1.ID, hop2.ID}, Proxy: Proxy{Type: ProxyHTTP, Address: "localhost", Port: 8080}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.Save(tc.host); err == nil {
				t.Fatalf("accepted invalid jump config: %+v", tc.host)
			}
		})
	}

	// Deleting any hop referenced in JumpIDs must be rejected until detached.
	if _, err := s.Delete(hop1.ID); err == nil {
		t.Fatal("in-use first jump host was deleted")
	}
	if _, err := s.Delete(hop2.ID); err == nil {
		t.Fatal("in-use second jump host was deleted")
	}
	target.JumpID = ""
	target.JumpIDs = nil
	if _, err := s.Save(target); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Delete(hop2.ID); err != nil {
		t.Fatal(err)
	}

	// Verify MaxJumpHops limit (8 hops allowed, 9 hops rejected).
	prev := hop1
	for i := 1; i <= MaxJumpHops; i++ {
		prev = add(fmt.Sprintf("chain-%d.test", i), prev.ID)
	}
	if _, err := s.Save(Host{Address: "too-deep.test", User: "dev", Port: 22, JumpID: prev.ID}); err == nil {
		t.Fatal("accepted chain deeper than MaxJumpHops")
	}
}
