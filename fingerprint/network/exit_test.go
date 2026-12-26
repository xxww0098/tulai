package network

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestExitChecksOneHTTPSOriginAndInfersRegion(t *testing.T) {
	for _, tc := range []struct{ country, lang, zone string }{
		{"CN", "zh-CN", "Asia/Shanghai"}, {"US", "en-US", "America/New_York"}, {"JP", "ja-JP", "Asia/Tokyo"}, {"DE", "de-DE", "Europe/Berlin"},
	} {
		t.Run(tc.country, func(t *testing.T) {
			tr := localTransport(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Host != "api.ip.sb" || r.RequestURI != "/geoip" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
				fmt.Fprintf(w, `{"ip":"203.0.113.52","country_code":%q,"timezone":%q,"city":"fixture","latitude":45}`, tc.country, tc.zone)
			})
			got, err := check(t.Context(), tr)
			if err != nil || got.IP != "203.0.113.52" || got.Language != tc.lang || got.Timezone != tc.zone || got.Proxied || got.LatencyMS <= 0 {
				t.Fatalf("exit=%+v %v", got, err)
			}
		})
	}
}

func localTransport(t *testing.T, handler http.HandlerFunc) *http.Transport {
	t.Helper()
	s := httptest.NewTLSServer(handler)
	t.Cleanup(s.Close)
	tr := s.Client().Transport.(*http.Transport).Clone()
	t.Cleanup(tr.CloseIdleConnections)
	tr.Proxy = nil
	tr.TLSClientConfig.ServerName = "example.com" // httptest certificate
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, s.Listener.Addr().String())
	}
	return tr
}

func TestExitRejectsMalformedRepliesAndRedirects(t *testing.T) {
	for _, body := range []string{"redirect", `{"ip":"127.0.0.1","country_code":"US","timezone":"UTC"}`,
		`{"ip":"203.0.113.1","country_code":"US","timezone":"x/bogus"}`, `{"ip":"203.0.113.1","country_code":"XYZ"}`,
		"{}", strings.Repeat("x", 16<<10+1)} {
		var hits atomic.Int32
		tr := localTransport(t, func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			if body == "redirect" {
				http.Redirect(w, r, "https://api.ip.sb/redirect", 302)
				return
			}
			fmt.Fprint(w, body)
		})
		if _, err := check(t.Context(), tr); err == nil || hits.Load() != 1 {
			t.Fatalf("unexpected lookup result: %v, count=%d", err, hits.Load())
		}
	}
}

func TestProxyNeverFallsBackOrDisclosesCredentials(t *testing.T) {
	t.Setenv("NO_PROXY", "*")
	for _, bad := range []string{"ftp://127.0.0.1:20", "http://one", "http://x:0", "socks5://user:secret@example.com:1080", "http://:3100", "  "} {
		if _, err := transportFor(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, raw := range []string{"http://example.com:8080", "socks5://example.com:1080"} {
		tr, err := transportFor(raw)
		if err != nil {
			t.Fatal(err)
		}
		p, err := tr.Proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: "api.ip.sb"}})
		if err != nil || p.String() != raw {
			t.Fatal("ignored account proxy")
		}
	}
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != "CONNECT" || r.Host != "api.ip.sb:443" || r.Header.Get("Proxy-Authorization") == "" {
			t.Error("expected authenticated proxy tunnel")
		}
		w.WriteHeader(407)
	}))
	defer proxy.Close()
	addr := strings.Replace(proxy.URL, "://", "://credential:secret@", 1)
	_, err := Check(t.Context(), addr)
	if err == nil || hits.Load() != 1 || strings.Contains(err.Error(), "credential") || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatal("unredacted or invalid proxy failure", err)
	}
}
