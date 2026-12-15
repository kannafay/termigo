package host

import "testing"

func TestJumpReferences(t *testing.T) {
	s := New(t.TempDir())
	add := func(address, jumpID string) Host {
		t.Helper()
		items, err := s.Save(Host{Address: address, User: "dev", Port: 22, JumpID: jumpID})
		if err != nil {
			t.Fatal(err)
		}
		return items[len(items)-1]
	}
	gateway := add("gateway.test", "")
	target := add("target.test", gateway.ID)
	other := add("other.test", "")
	for _, pair := range []struct {
		h   Host
		ref string
	}{
		{target, "missing"}, {target, target.ID}, {gateway, target.ID}, {gateway, other.ID}, {other, target.ID},
	} {
		h := pair.h
		h.JumpID = pair.ref
		if _, err := s.Save(h); err == nil {
			t.Errorf("invalid jump %s via %s", h.Name, pair.ref)
		}
	}
	withProxy := target
	withProxy.Proxy = Proxy{Type: ProxyHTTP, Address: "localhost", Port: 8080}
	if _, err := s.Save(withProxy); err == nil {
		t.Fatal("ambiguous route accepted")
	}
	if _, err := s.Delete(gateway.ID); err == nil {
		t.Fatal("in-use jump host was deleted")
	}
	if h, err := s.Lookup(target.ID); err != nil || h.JumpID != gateway.ID {
		t.Fatal("lost jump host setting")
	}
	target.JumpID = ""
	if _, err := s.Save(target); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Delete(gateway.ID); err != nil {
		t.Fatal(err)
	}
}
