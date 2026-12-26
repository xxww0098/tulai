// Package network provides the opt-in, single-request exit check for a
// managed Chromium proxy. It has no provider URLs, cookie jar or credentials.
package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"

	"golang.org/x/text/language"
)

const endpoint = "https://api.ip.sb/geoip"

type Exit struct {
	IP          string `json:"ip"`
	CountryCode string `json:"countryCode"`
	City        string `json:"city"`
	Language    string `json:"language"`
	Timezone    string `json:"timezone"`
	LatencyMS   int64  `json:"latencyMs"`
	Proxied     bool   `json:"proxied"`
}

// Check sends no account information. Never follow redirects, consult
// NO_PROXY, or retry directly if the selected proxy fails.
func Check(ctx context.Context, proxy string) (Exit, error) {
	transport, err := transportFor(proxy)
	if err != nil {
		return Exit{}, err
	}
	defer transport.CloseIdleConnections()
	return check(ctx, transport)
}

func transportFor(proxy string) (*http.Transport, error) {
	t := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10, TLSHandshakeTimeout: 6 * time.Second,
		DialContext: (&net.Dialer{Timeout: 6 * time.Second}).DialContext}
	if proxy == "" {
		return t, nil
	}
	u, err := url.Parse(proxy)
	invalid := errors.New("请检查代理地址和端口")
	if err != nil || (u.Scheme != "http" && u.Scheme != "socks5") || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, invalid
	}
	if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
		return nil, invalid
	}
	if u.Scheme == "socks5" && u.User != nil {
		return nil, errors.New("受管 Chromium 不支持带认证的 SOCKS5 代理，请使用 HTTP 代理")
	}
	t.Proxy = http.ProxyURL(u)
	return t, nil
}

func check(ctx context.Context, t *http.Transport) (Exit, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client := &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Exit{}, err
	}
	req.Header.Set("User-Agent", "Tulai/Chromium-Exit-Check")
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Exit{}, ctx.Err()
		}
		if t.Proxy != nil {
			return Exit{}, errors.New("代理连接或认证失败，未尝试直连。请检查代理与网络设置")
		}
		return Exit{}, errors.New("无法连接出口检测服务，请检查网络连接")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Exit{}, fmt.Errorf("出口检测服务返回 HTTP %d", res.StatusCode)
	}
	const limit = 16 << 10
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var body struct {
		IP       string `json:"ip"`
		Country  string `json:"country_code"`
		City     string `json:"city"`
		Timezone string `json:"timezone"`
	}
	invalid := errors.New("出口检测服务返回的数据无效")
	if err != nil || len(data) > limit || json.Unmarshal(data, &body) != nil {
		return Exit{}, invalid
	}
	ip, err := netip.ParseAddr(body.IP)
	if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return Exit{}, invalid
	}
	code := strings.ToUpper(body.Country)
	region, err := language.ParseRegion(code)
	if len(code) != 2 || err != nil || !region.IsCountry() {
		return Exit{}, invalid
	}
	if len(body.City) > 128 || strings.IndexFunc(body.City, unicode.IsControl) != -1 {
		body.City = ""
	}
	if len(body.Timezone) > 128 || body.Timezone == "Local" {
		return Exit{}, invalid
	}
	if _, err := time.LoadLocation(body.Timezone); err != nil {
		return Exit{}, invalid
	}
	tag, _ := language.Compose(region)
	base, confidence := tag.Base()
	lang := ""
	if confidence != language.No && base.String() != "und" {
		lang = base.String() + "-" + code
	}
	return Exit{IP: ip.Unmap().String(), CountryCode: code, City: body.City, Language: lang, Timezone: body.Timezone,
		LatencyMS: max(1, time.Since(start).Milliseconds()), Proxied: t.Proxy != nil}, nil
}
