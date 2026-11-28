package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"

	"github.com/xxww0098/tulai/internal/fingerprint"
)

type renderedRedirectGuardKey struct{}

// Get streams a resource and applies browser cookies only to the captured origin.
// Redirects are processed individually so credentials never move across origins.
func (s *RenderedSession) Get(ctx context.Context, rawURL string, prepare func(*http.Request)) (*Response, error) {
	s.mu.RLock()
	tab := s.tab
	start := s.start
	page := s.pageURL
	pageIP := s.pageIP
	startIP := s.startIP
	s.mu.RUnlock()
	if tab == nil {
		return nil, errors.New("下载浏览器已关闭，请重新打开")
	}
	if err := tab.Err(); err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("请先采集浏览器当前网页")
	}
	initial, err := crawlURL(nil, rawURL)
	if err != nil || initial.User != nil {
		return nil, errors.New("图片地址必须是不含账号密码的 HTTP / HTTPS 地址")
	}
	requestCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(tab, cancel)
	cleanup := func() { stop(); cancel() }
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, initial.String(), nil)
	if err != nil {
		cleanup()
		return nil, err
	}
	if prepare != nil {
		prepare(request)
	}
	request.URL = initial
	for name := range request.Header {
		switch http.CanonicalHeaderKey(name) {
		case "Accept", "Accept-Encoding", "User-Agent", "Referer", "Range", "If-Range":
		default:
			cleanup()
			return nil, fmt.Errorf("浏览器下载不支持自定义请求头 %s", name)
		}
	}
	for redirects := 0; redirects < 10; redirects++ {
		current, err := crawlURL(nil, request.URL.String())
		if err != nil || current.User != nil {
			cleanup()
			return nil, errors.New("图片重定向地址无效")
		}
		if guard, ok := ctx.Value(renderedRedirectGuardKey{}).(func(*url.URL) bool); ok && !guard(current) {
			cleanup()
			return nil, errors.New("浏览器请求的网页地址已改变，可能需要登录或安全验证")
		}
		if public, _ := ctx.Value(publicDownloadKey{}).(bool); public {
			if _, err := publicImageURL(current.String()); err != nil {
				cleanup()
				return nil, err
			}
		}
		var cookies []*network.Cookie
		if sameOrigin(page, current) {
			cookies, err = s.cookies(requestCtx, current)
			if err != nil {
				cleanup()
				return nil, err
			}
		}
		policy := safeDownloadPolicy{}
		if pageIP.IsValid() && pageIP == startIP && sameOrigin(start, page) && !isPublicDownloadIP(pageIP) && (sameOrigin(page, current) ||
			(pageIP.IsLoopback() && strings.EqualFold(page.Hostname(), current.Hostname()))) {
			policy.allowedLocal = pageIP
		}
		hopCtx := context.WithValue(requestCtx, safeDownloadPolicyKey{}, policy)
		hopCtx = context.WithValue(hopCtx, publicDownloadKey{}, false)
		response, err := s.getter.Get(hopCtx, current.String(), func(r *http.Request) {
			for name, values := range request.Header {
				name = http.CanonicalHeaderKey(name)
				if name == "Referer" || (!sameOrigin(initial, current) && (name == "Range" || name == "If-Range")) {
					continue
				}
				r.Header[name] = append([]string(nil), values...)
			}
			if ref := imageReferer(page.String(), current.String()); ref != "" {
				r.Header.Set("Referer", ref)
			} else {
				r.Header.Del("Referer")
			}
			for _, cookie := range cookies {
				r.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
			}
		})
		if err != nil {
			cleanup()
			return nil, err
		}
		if response.StatusCode == 301 || response.StatusCode == 302 || response.StatusCode == 303 || response.StatusCode == 307 || response.StatusCode == 308 {
			location := response.Header.Get("Location")
			if location != "" {
				_ = response.Body.Close()
				next, err := crawlURL(current, location)
				if err != nil || next.User != nil {
					cleanup()
					return nil, errors.New("图片重定向地址无效")
				}
				request.URL = next
				continue
			}
		}
		response.Body = &renderedBody{ReadCloser: response.Body, cleanup: cleanup}
		return response, nil
	}
	cleanup()
	return nil, errors.New("图片重定向次数过多")
}

func (s *RenderedSession) cookies(ctx context.Context, target *url.URL) ([]*network.Cookie, error) {
	var cookies []*network.Cookie
	err := s.run(ctx, fingerprint.ActionFunc(func(ec context.Context) error {
		var err error
		cookies, err = network.GetCookies().WithURLs([]string{target.String()}).Do(ec)
		return err
	}))
	if err != nil {
		return nil, err
	}
	filtered := cookies[:0]
	for _, cookie := range cookies {
		// shortcut: partitioned cookies are skipped until their top-level site can be validated.
		if cookie == nil || cookie.PartitionKey != nil || cookie.PartitionKeyOpaque || (cookie.Secure && target.Scheme != "https") ||
			(!cookie.Session && cookie.Expires > 0 && cookie.Expires <= float64(time.Now().Unix())) ||
			!renderedCookieMatches(cookie, target) {
			continue
		}
		filtered = append(filtered, cookie)
	}
	sort.SliceStable(filtered, func(i, j int) bool { return len(filtered[i].Path) > len(filtered[j].Path) })
	return filtered, nil
}

func renderedCookieMatches(cookie *network.Cookie, target *url.URL) bool {
	host, domain := strings.ToLower(target.Hostname()), strings.ToLower(cookie.Domain)
	if strings.HasPrefix(domain, ".") {
		domain = strings.TrimPrefix(domain, ".")
		if host != domain && !strings.HasSuffix(host, "."+domain) {
			return false
		}
	} else if host != domain {
		return false
	}
	path := target.EscapedPath()
	if path == "" {
		path = "/"
	}
	cookiePath := cookie.Path
	if cookiePath == "" {
		cookiePath = "/"
	}
	return path == cookiePath || (strings.HasPrefix(path, cookiePath) &&
		(strings.HasSuffix(cookiePath, "/") || (len(path) > len(cookiePath) && path[len(cookiePath)] == '/')))
}

type safeDownloadPolicy struct{ allowedLocal netip.Addr }
type safeDownloadPolicyKey struct{}

var nonPublicDownloadPrefixes = func() []netip.Prefix {
	var prefixes []netip.Prefix
	for _, raw := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
		"172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20", "5f00::/16",
	} {
		prefixes = append(prefixes, netip.MustParsePrefix(raw))
	}
	return prefixes
}()

func isPublicDownloadIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range nonPublicDownloadPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func safeDownloadDial(ctx context.Context, networkName, address string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}
	return safeDownloadDialWith(ctx, networkName, address, lookupImageIPs, dialer.DialContext)
}

func safeDownloadDialWith(ctx context.Context, networkName, address string,
	lookup func(context.Context, string, string) ([]netip.Addr, error),
	dial func(context.Context, string, string) (net.Conn, error),
) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || (networkName != "tcp" && networkName != "tcp4" && networkName != "tcp6") {
		return nil, errors.New("下载目标地址无效")
	}
	ips, err := lookup(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("解析下载目标失败: %w", err)
	}
	policy, _ := ctx.Value(safeDownloadPolicyKey{}).(safeDownloadPolicy)
	var last error
	for _, rawIP := range ips {
		ip := rawIP.Unmap()
		if !ip.IsValid() || imageFakeIPRange.Contains(ip) || (networkName == "tcp4" && !ip.Is4()) || (networkName == "tcp6" && !ip.Is6()) ||
			(!isPublicDownloadIP(ip) && (!policy.allowedLocal.IsValid() || ip != policy.allowedLocal.Unmap())) {
			continue
		}
		conn, err := dial(ctx, networkName, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	if last != nil {
		return nil, last
	}
	return nil, errors.New("出于安全限制，网页图片不能访问其他内网地址")
}

type renderedBody struct {
	io.ReadCloser
	cleanup func()
	once    sync.Once
	err     error
}

func (b *renderedBody) Close() error {
	b.once.Do(func() { b.err = b.ReadCloser.Close(); b.cleanup() })
	return b.err
}
