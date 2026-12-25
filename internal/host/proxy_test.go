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
	} {
		h.Proxy = p
		if _, err := book.Save(h); err == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	h.Proxy = Proxy{Type: ProxySOCKS5, Address: " [::1] ", Port: 1080, User: " dev "}
	items, err := book.Save(h)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := New(dir).Lookup(items[0].ID)
	if err != nil || saved.Proxy != (Proxy{Type: ProxySOCKS5, Address: "::1", Port: 1080, User: "dev"}) {
		t.Fatalf("proxy: %+v %v", saved.Proxy, err)
	}
	saved.Proxy = Proxy{Type: ProxyDirect, Address: "ignored.example", Port: 9999, User: "ignored"}
	items, err = book.Save(saved)
	if err != nil {
		t.Fatal(err)
	}
	directSaved, err := New(dir).Lookup(items[0].ID)
	if err != nil || directSaved.Proxy != (Proxy{Type: ProxyDirect}) {
		t.Fatalf("direct override: %+v %v", directSaved.Proxy, err)
	}
	if directSaved.Proxy.HasCustom() {
		t.Fatal("ProxyDirect must not report HasCustom()")
	}
	directSaved.Proxy = Proxy{}
	if _, err := book.Save(directSaved); err != nil || bytes.Contains(testFile(t, book.path), []byte(`"proxy"`)) {
		t.Fatal("global-default mode preserved proxy settings")
	}
}
