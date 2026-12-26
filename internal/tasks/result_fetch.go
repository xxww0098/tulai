package tasks

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/netproxy"
)

const (
	defaultMaxResultFetchBytes = 64 << 20
	defaultResultFetchUA       = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
	maxResultFetchAttemptShift = 6
)

type resultFetchTransferError struct{ err error }

func (e *resultFetchTransferError) Error() string { return "结果图拉取失败: " + e.err.Error() }
func (e *resultFetchTransferError) Unwrap() error { return e.err }

type resultFetchStatusError struct {
	url        string
	statusCode int
	retryAfter time.Duration
}

func (e *resultFetchStatusError) Error() string {
	return "结果图被服务器拒绝: HTTP " + strconv.Itoa(e.statusCode)
}

func (e *resultFetchStatusError) retryable() bool {
	switch e.statusCode {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooEarly, http.StatusTooManyRequests:
		return true
	}
	return e.statusCode >= 500
}

type resultHostBudget struct {
	active       int
	blockedUntil time.Time
	waiters      []chan struct{}
}

type resultHostLimiter struct {
	mu    sync.Mutex
	limit int
	hosts map[string]*resultHostBudget
}

func newResultHostLimiter(limit int) *resultHostLimiter {
	if limit <= 0 {
		limit = 4
	}
	return &resultHostLimiter{limit: limit, hosts: map[string]*resultHostBudget{}}
}

func (h *resultHostLimiter) acquire(ctx context.Context, rawURL string) (func(), error) {
	host := resultCanonicalHost(rawURL)
	if host == "" {
		return nil, errors.New("地址没有有效的主机名: " + rawURL)
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h.mu.Lock()
		budget := h.hosts[host]
		if budget == nil {
			budget = &resultHostBudget{}
			h.hosts[host] = budget
		}
		cooldown := time.Until(budget.blockedUntil)
		if budget.active < h.limit && cooldown <= 0 {
			budget.active++
			h.mu.Unlock()
			var once sync.Once
			return func() { once.Do(func() { h.release(host) }) }, nil
		}
		ch := make(chan struct{})
		budget.waiters = append(budget.waiters, ch)
		h.mu.Unlock()
		var timer <-chan time.Time
		if cooldown > 0 {
			t := time.NewTimer(cooldown)
			timer = t.C
			select {
			case <-ctx.Done():
				t.Stop()
				return nil, ctx.Err()
			case <-ch:
				t.Stop()
			case <-timer:
			}
			continue
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ch:
		}
	}
}

func (h *resultHostLimiter) release(host string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	budget := h.hosts[host]
	if budget == nil {
		return
	}
	budget.active--
	h.notify(budget)
}

func (h *resultHostLimiter) cooldown(rawURL string, delay time.Duration) {
	if delay <= 0 {
		return
	}
	host := resultCanonicalHost(rawURL)
	if host == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	budget := h.hosts[host]
	if budget == nil {
		budget = &resultHostBudget{}
		h.hosts[host] = budget
	}
	until := time.Now().Add(delay)
	if until.After(budget.blockedUntil) {
		budget.blockedUntil = until
		h.notify(budget)
	}
}

func (h *resultHostLimiter) notify(budget *resultHostBudget) {
	waiters := budget.waiters
	budget.waiters = nil
	for _, ch := range waiters {
		close(ch)
	}
}

type resultFetcher struct {
	client    *http.Client
	host      *resultHostLimiter
	retries   int
	retryBase time.Duration
	maxBytes  int64
}

func newDirectResultFetcher(proxy string, conc, retries int) *resultFetcher {
	transport := &http.Transport{
		Proxy:                 netproxy.HTTPProxyFunc(proxy, nil),
		DialContext:           (&net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &resultFetcher{
		client: &http.Client{
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("重定向次数过多")
				}
				if len(via) > 0 && !sameURLOrigin(via[0].URL, req.URL) {
					req.Header.Del("Cookie")
					req.Header.Del("Authorization")
				}
				if ref, err := url.Parse(req.Header.Get("Referer")); err == nil && ref.Host != "" {
					if ref.Scheme == "https" && req.URL.Scheme == "http" {
						req.Header.Del("Referer")
					} else if !sameURLOrigin(ref, req.URL) {
						req.Header.Set("Referer", ref.Scheme+"://"+ref.Host+"/")
					}
				}
				return nil
			},
		},
		host:      newResultHostLimiter(conc),
		retries:   max(0, retries),
		retryBase: 500 * time.Millisecond,
		maxBytes:  defaultMaxResultFetchBytes,
	}
}

func (f *resultFetcher) FetchBytes(ctx context.Context, rawURL string) ([]byte, error) {
	if f == nil || f.client == nil {
		return nil, errors.New("未配置结果图拉取客户端")
	}
	limit := f.maxBytes
	if limit <= 0 {
		limit = defaultMaxResultFetchBytes
	}
	var last error
	for attempt := 0; attempt <= f.retries; attempt++ {
		data, err := f.once(ctx, rawURL, limit)
		if err == nil {
			return data, nil
		}
		last = err
		if attempt == f.retries || ctx.Err() != nil || !shouldRetryResultFetch(err) {
			return nil, err
		}
		delay := resultFetchRetryDelay(err, attempt, f.retryBase)
		var status *resultFetchStatusError
		if errors.As(err, &status) && f.host != nil {
			target := status.url
			if target == "" {
				target = rawURL
			}
			f.host.cooldown(target, delay)
		}
		if err := waitResultFetch(ctx, delay); err != nil {
			return nil, err
		}
	}
	return nil, last
}

func (f *resultFetcher) once(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	release := func() {}
	if f.host != nil {
		var err error
		release, err = f.host.acquire(ctx, rawURL)
		if err != nil {
			return nil, err
		}
	}
	defer release()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultResultFetchUA)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")
	req.Header.Set("Accept-Encoding", "identity")

	resp, err := f.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &resultFetchTransferError{err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &resultFetchStatusError{
			url:        resp.Request.URL.String(),
			statusCode: resp.StatusCode,
			retryAfter: parseResultRetryAfter(resp.Header.Get("Retry-After"), time.Now()),
		}
	}
	if resp.ContentLength > limit {
		return nil, errors.New("结果图超过大小上限")
	}

	var buf bytes.Buffer
	chunk := make([]byte, 32*1024)
	var written int64
	for {
		n, readErr := resp.Body.Read(chunk)
		if n > 0 {
			written += int64(n)
			if written > limit {
				return nil, errors.New("结果图超过大小上限")
			}
			buf.Write(chunk[:n])
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, &resultFetchTransferError{err: readErr}
		}
	}
	if resp.ContentLength >= 0 && written != resp.ContentLength {
		return nil, &resultFetchTransferError{err: errors.New("响应长度与 Content-Length 不符")}
	}
	return buf.Bytes(), nil
}

func shouldRetryResultFetch(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var status *resultFetchStatusError
	if errors.As(err, &status) {
		return status.retryable()
	}
	var transfer *resultFetchTransferError
	return errors.As(err, &transfer)
}

func resultFetchRetryDelay(err error, attempt int, base time.Duration) time.Duration {
	var status *resultFetchStatusError
	if errors.As(err, &status) && status.retryAfter > 0 {
		return status.retryAfter
	}
	if base <= 0 {
		base = 500 * time.Millisecond
	}
	if attempt > maxResultFetchAttemptShift {
		attempt = maxResultFetchAttemptShift
	}
	delay := base << attempt
	if delay <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(delay))) + time.Nanosecond
}

func parseResultRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	when, err := http.ParseTime(value)
	if err != nil || !when.After(now) {
		return 0
	}
	return when.Sub(now)
}

func waitResultFetch(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func resultCanonicalHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

func sameURLOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	if !strings.EqualFold(a.Scheme, b.Scheme) {
		return false
	}
	hostA := strings.ToLower(a.Hostname())
	hostB := strings.ToLower(b.Hostname())
	if hostA != hostB {
		return false
	}
	portA := a.Port()
	if portA == "" {
		portA = defaultSchemePort(a.Scheme)
	}
	portB := b.Port()
	if portB == "" {
		portB = defaultSchemePort(b.Scheme)
	}
	return portA == portB
}

func defaultSchemePort(scheme string) string {
	switch strings.ToLower(scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	default:
		return ""
	}
}
