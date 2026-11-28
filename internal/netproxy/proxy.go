// Package netproxy shares HTTP proxy transport builders and standard proxy
// environment variable keys across internal packages.
package netproxy

import (
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/net/http/httpproxy"
)

// EnvKeys lists standard proxy environment variable names in precedence order.
var EnvKeys = []string{
	"HTTPS_PROXY", "https_proxy",
	"ALL_PROXY", "all_proxy",
	"HTTP_PROXY", "http_proxy",
}

// HasEnv reports whether any standard proxy environment variable is non-empty.
func HasEnv() bool {
	for _, key := range EnvKeys {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return true
		}
	}
	return false
}

// HTTPProxyFunc returns an http.Transport Proxy function for raw if it parses
// as a URL with a non-empty host, honoring NO_PROXY from the environment.
// Otherwise it returns fallback.
func HTTPProxyFunc(raw string, fallback func(*http.Request) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return fallback
	}
	config := httpproxy.Config{
		HTTPProxy:  parsed.String(),
		HTTPSProxy: parsed.String(),
		NoProxy:    httpproxy.FromEnvironment().NoProxy,
	}
	proxyForURL := config.ProxyFunc()
	return func(req *http.Request) (*url.URL, error) {
		return proxyForURL(req.URL)
	}
}
