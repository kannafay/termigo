package host

import (
	"bytes"
	"testing"
)

func TestProxySettings(t *testing.T) {
	dir := t.TempDir()
	book := New(dir)
	h := Host{User: "dev", Address: "db.example.test", Port: 22}
	for _, p := range []Proxy{
		{Type: "other", Address: "localhost", Port: 1080},
		{Address: "localhost", Port: 1080},
		{Type: ProxySOCKS5, Address: "localhost", Port: 65536},
		{Type: ProxyHTTP, Address: "http://host", Port: 8080},
		{Type: ProxyHTTP, Address: "user:password@host", Port: 8080},
		{Type: ProxyHTTP, Address: "localhost", Port: 8080, User: "user:password"},
		{Type: ProxyHTTP, Address: "localhost", Port: 8080, User: "a\nb"},
		{Type: ProxyNode, NodeID: ""},
		{Type: ProxyNode, NodeID: "bad\nid"},
	} {
		h.Proxy = p
		if _, err := book.Save(h); err == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	h.Proxy = Proxy{Type: ProxyNode, Address: "ignored.example", Port: 9999, User: "ignored", NodeID: " pn_abc123 "}
	items, err := book.Save(h)
	if err != nil {
		t.Fatal(err)
	}
	nodeSaved, err := New(dir).Lookup(items[0].ID)
	if err != nil || nodeSaved.Proxy != (Proxy{Type: ProxyNode, NodeID: "pn_abc123"}) {
		t.Fatalf("node proxy: %+v %v", nodeSaved.Proxy, err)
	}
	if !nodeSaved.Proxy.HasCustom() {
		t.Fatal("ProxyNode must report HasCustom()")
	}
	nodeSaved.Proxy = Proxy{Type: ProxySOCKS5, Address: " [::1] ", Port: 1080, User: " dev ", NodeID: "stale"}
	items, err = book.Save(nodeSaved)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := New(dir).Lookup(items[0].ID)
	if err != nil || saved.Proxy != (Proxy{Type: ProxySOCKS5, Address: "::1", Port: 1080, User: "dev"}) {
		t.Fatalf("proxy: %+v %v", saved.Proxy, err)
	}
	saved.Proxy = Proxy{Type: ProxyGlobal, Address: "ignored.example", Port: 9999, User: "ignored"}
	items, err = book.Save(saved)
	if err != nil {
		t.Fatal(err)
	}
	globalSaved, err := New(dir).Lookup(items[0].ID)
	if err != nil || globalSaved.Proxy != (Proxy{Type: ProxyGlobal}) {
		t.Fatalf("global override: %+v %v", globalSaved.Proxy, err)
	}
	if globalSaved.Proxy.HasCustom() {
		t.Fatal("ProxyGlobal must not report HasCustom()")
	}
	globalSaved.Proxy = Proxy{Type: ProxyDirect, Address: "ignored.example", Port: 9999, User: "ignored"}
	items, err = book.Save(globalSaved)
	if err != nil {
		t.Fatal(err)
	}
	directSaved, err := New(dir).Lookup(items[0].ID)
	if err != nil || directSaved.Proxy != (Proxy{}) || bytes.Contains(testFile(t, book.path), []byte(`"proxy"`)) {
		t.Fatalf("direct default should omit proxy settings: %+v %v", directSaved.Proxy, err)
	}
	if directSaved.Proxy.HasCustom() {
		t.Fatal("default direct proxy must not report HasCustom()")
	}
}
