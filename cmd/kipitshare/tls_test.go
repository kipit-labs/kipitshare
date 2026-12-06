package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitshare/internal/config"
)

func TestListeners(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	app := wired{public: ok, admin: ok, both: ok}
	ctx := t.Context()
	addrs := func(list []listener) (out []string) {
		for _, l := range list {
			out = append(out, l.Addr)
		}
		return out
	}

	t.Run("plain", func(t *testing.T) {
		list := listeners(ctx, config.Config{Addr: ":8080"}, app)
		if len(list) != 1 || list[0].TLSConfig != nil || list[0].serves != "all" {
			t.Fatalf("listeners %+v", list)
		}
		split := listeners(ctx, config.Config{Addr: ":8080", AdminAddr: ":8090"}, app)
		if !slices.Equal(addrs(split), []string{":8080", ":8090"}) || split[0].TLSConfig != nil {
			t.Fatalf("split %v", addrs(split))
		}
	})

	// Split mode with built-in TLS: the public listener answers TLS for its domains only (TLS-ALPN-01 on the same
	// port), the admin stays plain behind the VPN, and the ACME HTTP listener sends everything else to https.
	// Nothing is fetched: a certificate is asked for on the first handshake, and refused for another host first.
	t.Run("tls", func(t *testing.T) {
		cfg := config.Config{Addr: ":8443", AdminAddr: ":8090", DataDir: t.TempDir(), TLSDomains: []string{"share.example.com"},
			ACMEHTTPAddr: ":8081"}
		list := listeners(ctx, cfg, app)
		if !slices.Equal(addrs(list), []string{":8443", ":8090", ":8081"}) {
			t.Fatalf("listeners %v", addrs(list))
		}
		pub := list[0].TLSConfig
		if pub == nil || list[1].TLSConfig != nil || list[2].TLSConfig != nil || !slices.Contains(pub.NextProtos, "acme-tls/1") {
			t.Fatalf("TLS on %+v", list)
		}
		if _, err := pub.GetCertificate(&tls.ClientHelloInfo{ServerName: "evil.example.com"}); err == nil {
			t.Error("a certificate for another host")
		}

		w := httptest.NewRecorder()
		list[2].Handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), "GET", "http://share.example.com/d/abc?x=1", nil))
		if w.Code != http.StatusFound || w.Header().Get("Location") != "https://share.example.com/d/abc?x=1" {
			t.Errorf("redirect %d %q", w.Code, w.Header().Get("Location"))
		}
	})
}
