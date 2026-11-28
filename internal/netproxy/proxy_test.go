package netproxy

import (
	"net/http"
	"net/url"
	"testing"
)

func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, k := range append(append([]string{}, EnvKeys...), "NO_PROXY", "no_proxy") {
		t.Setenv(k, "")
	}
}

func TestHasEnv(t *testing.T) {
	clearProxyEnv(t)
	if HasEnv() {
		t.Fatal("HasEnv() = true with empty env")
	}
	t.Setenv("https_proxy", "http://127.0.0.1:7890")
	if !HasEnv() {
		t.Fatal("HasEnv() = false with https_proxy set")
	}
}

func TestHTTPProxyFunc(t *testing.T) {
	clearProxyEnv(t)
	if fn := HTTPProxyFunc("", nil); fn != nil {
		t.Fatal("expected nil fallback for empty proxy")
	}
	if fn := HTTPProxyFunc("://bad", http.ProxyFromEnvironment); fn == nil {
		t.Fatal("expected non-nil fallback for invalid proxy URL")
	}
	fn := HTTPProxyFunc("socks5://127.0.0.1:1080", nil)
	if fn == nil {
		t.Fatal("expected proxy function for valid socks5 URL")
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	got, err := fn(req)
	if err != nil || got == nil || got.String() != "socks5://127.0.0.1:1080" {
		t.Fatalf("proxyFunc() = (%v, %v), want socks5://127.0.0.1:1080", got, err)
	}

	t.Setenv("NO_PROXY", "example.com")
	fnNoProxy := HTTPProxyFunc("http://127.0.0.1:8080", nil)
	got2, err2 := fnNoProxy(req)
	if err2 != nil || got2 != nil {
		t.Fatalf("NO_PROXY bypass = (%v, %v), want (nil, nil)", got2, err2)
	}
	var _ func(*http.Request) (*url.URL, error) = fnNoProxy
}
