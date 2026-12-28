package kernel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const downloadErrorPrefix = "Chromium 内核下载失败"

var (
	errDownloadStalled = errors.New("Chromium 内核下载长时间没有进度")
	errPartTimeout     = errors.New("Chromium 内核分片下载超时")
	errRangeMismatch   = errors.New("内核分段范围不匹配")
	errInvalidSize     = errors.New("内核大小异常")
	errSizeExceeded    = errors.New("内核下载大小超限")
	errIncomplete      = errors.New("内核下载不完整")
	errEmptyResponse   = errors.New("空响应")
	errInsecureRedir   = errors.New("拒绝不安全的重定向")
)

type httpStatusError struct{ code int }

func (e httpStatusError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

type kernelDownloadOptions struct {
	probeBytes     int64
	chunkSize      int64
	concurrency    int
	stallTimeout   time.Duration
	partTimeout    time.Duration
	probeGrace     time.Duration
	failCooldown   time.Duration
	retryDelay     time.Duration
	maxChunkRounds int
	client         *http.Client
	onProgress     func(done, total int64)
}

func defaultKernelDownloadOptions() kernelDownloadOptions {
	return kernelDownloadOptions{
		probeBytes:     256 << 10,
		chunkSize:      2 << 20,
		concurrency:    4,
		stallTimeout:   15 * time.Second,
		partTimeout:    60 * time.Second,
		probeGrace:     800 * time.Millisecond,
		failCooldown:   30 * time.Second,
		retryDelay:     300 * time.Millisecond,
		maxChunkRounds: 3,
	}
}

func validateKernelDownloadOptions(opts kernelDownloadOptions) error {
	if opts.probeBytes < 1 || opts.chunkSize < 1 || opts.concurrency < 1 ||
		opts.stallTimeout < 1 || opts.maxChunkRounds < 1 ||
		opts.partTimeout < 0 || opts.probeGrace < 0 || opts.failCooldown < 0 || opts.retryDelay < 0 {
		return errors.New("无效的内核下载参数")
	}
	return nil
}

// kernelDownloadURLs orders candidate download URLs with optional ghproxy-style
// mirrors (only for https://github.com/ URLs).
func kernelDownloadURLs(rawURL string, mirrors []string, directFirst bool) []string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	var mirrorURLs []string
	if strings.HasPrefix(rawURL, "https://github.com/") {
		for _, item := range mirrors {
			base := strings.TrimRight(strings.TrimSpace(item), "/")
			if base == "" {
				continue
			}
			u, err := url.Parse(base)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				continue
			}
			mirrorURLs = append(mirrorURLs, base+"/"+rawURL)
		}
	}
	ordered := make([]string, 0, len(mirrorURLs)+1)
	if directFirst {
		ordered = append(ordered, rawURL)
		ordered = append(ordered, mirrorURLs...)
	} else {
		ordered = append(ordered, mirrorURLs...)
		ordered = append(ordered, rawURL)
	}
	out := make([]string, 0, len(ordered))
	seen := make(map[string]bool, len(ordered))
	for _, u := range ordered {
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}

func newKernelDownloadClient(proxy string) (*http.Client, func(), error) {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 12 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if raw := strings.TrimSpace(proxy); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return nil, nil, fmt.Errorf("代理地址无效: %s", raw)
		}
		transport.Proxy = http.ProxyURL(u)
	}
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("重定向过多")
			}
			for _, prev := range via {
				if strings.EqualFold(prev.URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
					return errInsecureRedir
				}
			}
			return nil
		},
	}
	return client, transport.CloseIdleConnections, nil
}

var kernelDownloadFn = downloadKernelArchive

func downloadKernelArchive(ctx context.Context, rawURL, dest, proxy string, mirrors []string, directFirst bool, onProgress func(done, total int64)) error {
	if strings.TrimSpace(rawURL) == "" || strings.TrimSpace(dest) == "" {
		return errors.New("缺少 Chromium 内核下载地址或保存路径")
	}
	urls := kernelDownloadURLs(rawURL, mirrors, directFirst)
	if len(urls) == 0 {
		return errors.New("缺少 Chromium 内核下载地址或保存路径")
	}
	client, cleanup, err := newKernelDownloadClient(proxy)
	if err != nil {
		return err
	}
	defer cleanup()
	opts := defaultKernelDownloadOptions()
	opts.client = client
	opts.onProgress = onProgress
	return downloadArchiveWithOptions(ctx, urls, dest, opts)
}

func routeHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err == nil && u.Host != "" {
		return u.Host
	}
	return strings.TrimSpace(rawURL)
}

func formatDownloadNetError(err error) string {
	if err == nil {
		return "未知错误"
	}
	var host string
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if u, parseErr := url.Parse(urlErr.URL); parseErr == nil && u.Host != "" {
			host = u.Host
		}
		err = urlErr.Err
	}
	var statusErr httpStatusError
	if errors.As(err, &statusErr) {
		return statusErr.Error()
	}
	switch {
	case errors.Is(err, errRangeMismatch), errors.Is(err, errInvalidSize), errors.Is(err, errSizeExceeded),
		errors.Is(err, errIncomplete), errors.Is(err, errDownloadStalled), errors.Is(err, errPartTimeout),
		errors.Is(err, errEmptyResponse), errors.Is(err, errInsecureRedir):
		return err.Error()
	}
	var netErr net.Error
	msg := strings.TrimSpace(err.Error())
	lower := strings.ToLower(msg)
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) || strings.Contains(lower, "timeout"):
		if host != "" {
			return fmt.Sprintf("连接超时 (%s)", host)
		}
		return "连接超时"
	case strings.Contains(lower, "connection reset") || strings.Contains(lower, "broken pipe") || errors.Is(err, io.ErrUnexpectedEOF):
		return "连接中断"
	case strings.Contains(lower, "connection refused"):
		return "连接被拒绝"
	case strings.Contains(lower, "no such host") || strings.Contains(lower, "lookup "):
		return "域名解析失败"
	case strings.Contains(lower, "x509:") || strings.Contains(lower, "tls:") || strings.Contains(lower, "certificate"):
		return "TLS 握手失败"
	}
	if msg == "" {
		return "未知错误"
	}
	return msg
}

func summarizeRouteErrors(urls []string, errs map[string]error) string {
	parts := make([]string, 0, len(errs))
	seen := make(map[string]bool, len(errs))
	add := func(rawURL string, err error) {
		if err == nil {
			return
		}
		host := routeHost(rawURL)
		reason := formatDownloadNetError(err)
		entry := reason
		if host != "" {
			entry = host + ": " + reason
		}
		if !seen[entry] {
			seen[entry] = true
			parts = append(parts, entry)
		}
	}
	for _, u := range urls {
		add(u, errs[u])
	}
	for u, err := range errs {
		add(u, err)
	}
	if len(parts) == 0 {
		return "未知错误"
	}
	return strings.Join(parts, ", ")
}

func wrapDownloadError(rawURL string, err error) error {
	msg := formatDownloadNetError(err)
	if strings.HasPrefix(msg, downloadErrorPrefix) {
		return errors.New(msg)
	}
	if host := routeHost(rawURL); host != "" {
		return fmt.Errorf("%s: %s: %s", downloadErrorPrefix, host, msg)
	}
	return fmt.Errorf("%s: %s", downloadErrorPrefix, msg)
}

func isPermanentRouteError(err error) bool {
	if errors.Is(err, errRangeMismatch) || errors.Is(err, errInvalidSize) || errors.Is(err, errSizeExceeded) {
		return true
	}
	var statusErr httpStatusError
	if errors.As(err, &statusErr) {
		switch statusErr.code {
		case http.StatusOK, http.StatusBadRequest, http.StatusNotFound, http.StatusGone, http.StatusRequestedRangeNotSatisfiable:
			return true
		}
	}
	return false
}

func reusableRedirectURL(originalURL, finalURL string) string {
	if finalURL == "" || finalURL == originalURL {
		return ""
	}
	orig, err1 := url.Parse(originalURL)
	next, err2 := url.Parse(finalURL)
	if err1 != nil || err2 != nil || next.Host == "" {
		return ""
	}
	if next.Scheme != "http" && next.Scheme != "https" {
		return ""
	}
	if strings.EqualFold(orig.Scheme, "https") && !strings.EqualFold(next.Scheme, "https") {
		return ""
	}
	return next.String()
}

func sleepAbortable(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func watchdogTickInterval(stall, maxDur time.Duration) time.Duration {
	limit := stall
	if maxDur > 0 && maxDur < limit {
		limit = maxDur
	}
	interval := limit / 4
	if interval < 10*time.Millisecond {
		interval = 10 * time.Millisecond
	}
	if interval > 250*time.Millisecond {
		interval = 250 * time.Millisecond
	}
	return interval
}

func parseResponseSize(resp *http.Response, start, end, expected int64) (total int64, isRange bool, err error) {
	if resp.Body == nil {
		return 0, false, errEmptyResponse
	}
	if resp.StatusCode == http.StatusOK && start == 0 {
		if resp.ContentLength > maxArchiveSize {
			return 0, false, errInvalidSize
		}
		if resp.ContentLength < 0 {
			return 0, false, nil
		}
		return resp.ContentLength, false, nil
	}
	if resp.StatusCode != http.StatusPartialContent {
		return 0, false, httpStatusError{code: resp.StatusCode}
	}
	cr := strings.TrimSpace(resp.Header.Get("Content-Range"))
	if len(cr) < 6 || !strings.EqualFold(cr[:6], "bytes ") {
		return 0, false, errRangeMismatch
	}
	rangePart, totalPart, ok := strings.Cut(strings.TrimSpace(cr[6:]), "/")
	if !ok {
		return 0, false, errRangeMismatch
	}
	startStr, endStr, ok := strings.Cut(rangePart, "-")
	if !ok {
		return 0, false, errRangeMismatch
	}
	rStart, err1 := strconv.ParseInt(strings.TrimSpace(startStr), 10, 64)
	rEnd, err2 := strconv.ParseInt(strings.TrimSpace(endStr), 10, 64)
	rTotal, err3 := strconv.ParseInt(strings.TrimSpace(totalPart), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil ||
		rTotal <= 0 || rTotal > maxArchiveSize || rTotal <= start ||
		(expected > 0 && rTotal != expected) ||
		rStart != start || rEnd != min(end, rTotal-1) {
		return 0, false, errRangeMismatch
	}
	return rTotal, true, nil
}

type partResult struct {
	url      string
	finalURL string
	total    int64
	isRange  bool
	data     []byte
	body     io.ReadCloser
	cancel   context.CancelFunc
}

func (p *partResult) close() {
	if p == nil {
		return
	}
	if p.body != nil {
		_ = p.body.Close()
		p.body = nil
	}
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func readPart(
	ctx context.Context,
	client *http.Client,
	targetURL string,
	start, end, expected int64,
	stallTimeout, partTimeout time.Duration,
	onBytes func(got int64),
) (*partResult, error) {
	reqCtx, reqCancel := context.WithCancel(ctx)
	var watchErr atomic.Value
	var lastByte atomic.Int64
	started := time.Now()
	lastByte.Store(started.UnixNano())
	watchStop := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		ticker := time.NewTicker(watchdogTickInterval(stallTimeout, partTimeout))
		defer ticker.Stop()
		for {
			select {
			case <-watchStop:
				return
			case <-reqCtx.Done():
				return
			case now := <-ticker.C:
				if partTimeout > 0 && now.Sub(started) >= partTimeout {
					watchErr.Store(errPartTimeout)
					reqCancel()
					return
				}
				if now.Sub(time.Unix(0, lastByte.Load())) >= stallTimeout {
					watchErr.Store(errDownloadStalled)
					reqCancel()
					return
				}
			}
		}
	}()
	stopWatch := func() {
		close(watchStop)
		<-watchDone
	}
	storedWatchErr := func() error {
		if v, ok := watchErr.Load().(error); ok && ctx.Err() == nil {
			return v
		}
		return nil
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		stopWatch()
		reqCancel()
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "tulai-fingerprint")

	resp, err := client.Do(req)
	if err != nil {
		stopWatch()
		reqCancel()
		if we := storedWatchErr(); we != nil {
			return nil, we
		}
		return nil, err
	}

	total, isRange, err := parseResponseSize(resp, start, end, expected)
	if err != nil {
		_ = resp.Body.Close()
		stopWatch()
		reqCancel()
		return nil, err
	}
	target := int64(maxArchiveSize)
	if total > 0 {
		target = min(end+1, total) - start
	} else if end+1 < target {
		target = end + 1 - start
	}
	var buf bytes.Buffer
	if target > 0 && target <= 4<<20 {
		buf.Grow(int(target))
	}
	tmp := make([]byte, 32*1024)
	var received int64
	for received < target {
		n, rerr := resp.Body.Read(tmp)
		if n > 0 {
			lastByte.Store(time.Now().UnixNano())
			received += int64(n)
			if received > maxArchiveSize || (isRange && received > target) || (total > 0 && received > total) {
				_ = resp.Body.Close()
				stopWatch()
				reqCancel()
				return nil, errSizeExceeded
			}
			buf.Write(tmp[:n])
			if onBytes != nil {
				onBytes(received)
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			_ = resp.Body.Close()
			stopWatch()
			reqCancel()
			if we := storedWatchErr(); we != nil {
				return nil, we
			}
			return nil, rerr
		}
	}
	if received == 0 || (isRange && received != target) || (total > 0 && received < target) {
		_ = resp.Body.Close()
		stopWatch()
		reqCancel()
		return nil, errIncomplete
	}

	finalURL := ""
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	keepBody := !isRange && (total == 0 || received < total)
	if keepBody {
		// Caller takes ownership of body and reqCancel after probe watchdog stops.
		stopWatch()
		return &partResult{
			url:      targetURL,
			finalURL: finalURL,
			total:    total,
			isRange:  false,
			data:     buf.Bytes(),
			body:     resp.Body,
			cancel:   reqCancel,
		}, nil
	}
	_ = resp.Body.Close()
	stopWatch()
	reqCancel()
	return &partResult{
		url:      targetURL,
		finalURL: finalURL,
		total:    total,
		isRange:  isRange,
		data:     buf.Bytes(),
	}, nil
}

type probeOutcome struct {
	url  string
	part *partResult
	err  error
}

func probeRoutes(ctx context.Context, urls []string, opts kernelDownloadOptions) (*partResult, map[string]bool, error) {
	probeCtx, cancelProbe := context.WithCancel(ctx)
	results := make(chan probeOutcome, len(urls))
	var wg sync.WaitGroup
	for _, u := range urls {
		wg.Add(1)
		go func(rawURL string) {
			defer wg.Done()
			part, err := readPart(probeCtx, opts.client, rawURL, 0, opts.probeBytes-1, 0, opts.stallTimeout, 0, nil)
			if err == nil {
				part.url = rawURL
			}
			results <- probeOutcome{url: rawURL, part: part, err: err}
		}(u)
	}

	probeFailed := make(map[string]bool)
	errs := make(map[string]error)
	var winner *partResult
	var graceTimer *time.Timer
	var graceCh <-chan time.Time
	remaining := len(urls)

	for remaining > 0 {
		select {
		case res := <-results:
			remaining--
			if res.err != nil {
				if !errors.Is(res.err, context.Canceled) {
					probeFailed[res.url] = true
				}
				errs[res.url] = res.err
				continue
			}
			if res.part.isRange || res.part.body == nil {
				if winner != nil {
					winner.close()
				}
				winner = res.part
				remaining = 0
				continue
			}
			if winner == nil {
				winner = res.part
				if remaining == 0 || opts.probeGrace <= 0 {
					remaining = 0
					continue
				}
				graceTimer = time.NewTimer(opts.probeGrace)
				graceCh = graceTimer.C
			} else {
				res.part.close()
			}
		case <-graceCh:
			remaining = 0
		case <-ctx.Done():
			remaining = 0
		}
	}

	if graceTimer != nil {
		graceTimer.Stop()
	}
	cancelProbe()
	wg.Wait()
	close(results)
	for res := range results {
		if res.part != nil && res.part != winner {
			res.part.close()
		}
		if res.err != nil {
			if !errors.Is(res.err, context.Canceled) {
				probeFailed[res.url] = true
			}
			if winner == nil {
				errs[res.url] = res.err
			}
		}
	}

	if winner == nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, fmt.Errorf("%s: %s", downloadErrorPrefix, summarizeRouteErrors(urls, errs))
	}
	return winner, probeFailed, nil
}

type routeState struct {
	url              string
	index            int
	resolvedURL      string
	failures         int
	successes        int
	lastOkSeq        int
	cooldownUntil    time.Time
	permanentFailure bool
}

type routePool struct {
	mu           sync.Mutex
	routes       []*routeState
	okSeq        int
	failCooldown time.Duration
}

func newRoutePool(urls []string, winner *partResult, probeFailed map[string]bool, failCooldown time.Duration) *routePool {
	now := time.Now()
	var nonFailed, failed []string
	for _, u := range urls {
		if u == winner.url {
			continue
		}
		if probeFailed[u] {
			failed = append(failed, u)
		} else {
			nonFailed = append(nonFailed, u)
		}
	}
	ordered := make([]string, 0, len(urls))
	ordered = append(ordered, winner.url)
	ordered = append(ordered, nonFailed...)
	ordered = append(ordered, failed...)

	states := make([]*routeState, len(ordered))
	okSeq := 0
	for i, u := range ordered {
		if i == 0 {
			okSeq++
			states[i] = &routeState{
				url:         u,
				index:       i,
				resolvedURL: reusableRedirectURL(u, winner.finalURL),
				successes:   1,
				lastOkSeq:   okSeq,
			}
			continue
		}
		if probeFailed[u] {
			states[i] = &routeState{
				url:           u,
				index:         i,
				failures:      1,
				cooldownUntil: now.Add(failCooldown),
			}
			continue
		}
		states[i] = &routeState{url: u, index: i}
	}
	return &routePool{routes: states, okSeq: okSeq, failCooldown: failCooldown}
}

func (p *routePool) markPermanent(rawURL string) {
	p.mu.Lock()
	for _, r := range p.routes {
		if r.url == rawURL {
			r.permanentFailure = true
			break
		}
	}
	p.mu.Unlock()
}

func (p *routePool) hasEligible() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, r := range p.routes {
		if !r.permanentFailure {
			return true
		}
	}
	return false
}

func (p *routePool) pick(tried map[*routeState]bool, now time.Time) (route *routeState, targetURL string, usingRedirect bool, eligible int, usedCooldown bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var warm, all []*routeState
	for _, r := range p.routes {
		if r.permanentFailure {
			continue
		}
		eligible++
		if tried[r] {
			continue
		}
		all = append(all, r)
		if !now.Before(r.cooldownUntil) {
			warm = append(warm, r)
		}
	}
	if len(all) == 0 {
		return nil, "", false, eligible, false
	}
	pool := warm
	if len(pool) == 0 {
		pool = all
		usedCooldown = true
	}
	slices.SortFunc(pool, func(a, b *routeState) int {
		af, bf := 1, 1
		if a.failures == 0 {
			af = 0
		}
		if b.failures == 0 {
			bf = 0
		}
		if af != bf {
			return af - bf
		}
		as, bs := 1, 1
		if a.successes > 0 {
			as = 0
		}
		if b.successes > 0 {
			bs = 0
		}
		if as != bs {
			return as - bs
		}
		if a.failures != b.failures {
			return a.failures - b.failures
		}
		if a.lastOkSeq != b.lastOkSeq {
			return b.lastOkSeq - a.lastOkSeq
		}
		return a.index - b.index
	})
	best := pool[0]
	if best.resolvedURL != "" {
		return best, best.resolvedURL, true, eligible, usedCooldown
	}
	return best, best.url, false, eligible, usedCooldown
}

func (p *routePool) hasWarmTried(tried map[*routeState]bool, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for r := range tried {
		if !r.permanentFailure && !now.Before(r.cooldownUntil) {
			return true
		}
	}
	return false
}

func (p *routePool) recordSuccess(r *routeState, finalURL string) {
	p.mu.Lock()
	r.failures = 0
	r.cooldownUntil = time.Time{}
	r.successes++
	p.okSeq++
	r.lastOkSeq = p.okSeq
	r.resolvedURL = reusableRedirectURL(r.url, finalURL)
	p.mu.Unlock()
}

func (p *routePool) recordFailure(r *routeState, usingRedirect bool, err error) {
	p.mu.Lock()
	r.failures++
	if usingRedirect {
		r.resolvedURL = ""
		p.mu.Unlock()
		return
	}
	if isPermanentRouteError(err) {
		r.permanentFailure = true
	} else if r.successes == 0 || r.failures >= 2 {
		r.cooldownUntil = time.Now().Add(p.failCooldown)
	}
	p.mu.Unlock()
}

func dedupeStrings(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func downloadArchiveWithOptions(ctx context.Context, urls []string, dest string, opts kernelDownloadOptions) error {
	if err := validateKernelDownloadOptions(opts); err != nil {
		return err
	}
	urls = dedupeStrings(urls)
	if len(urls) == 0 || strings.TrimSpace(dest) == "" {
		return errors.New("缺少 Chromium 内核下载地址或保存路径")
	}
	if opts.client == nil {
		opts.client = http.DefaultClient
	}

	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(dest)
		}
	}()

	winner, probeFailed, err := probeRoutes(ctx, urls, opts)
	if err != nil {
		return err
	}
	defer winner.close()

	total := winner.total
	done := int64(len(winner.data))
	if _, err := f.WriteAt(winner.data, 0); err != nil {
		return err
	}
	winner.data = nil

	var progressMu sync.Mutex
	var maxReported int64
	var lastEmit time.Time
	emitProgress := func(cur, tot int64, force bool) {
		if opts.onProgress == nil {
			return
		}
		clamped := cur
		if tot > 0 && !force && clamped >= tot {
			clamped = tot - 1
		}
		now := time.Now()
		progressMu.Lock()
		if !force && !lastEmit.IsZero() && now.Sub(lastEmit) < 150*time.Millisecond {
			progressMu.Unlock()
			return
		}
		if clamped < maxReported {
			clamped = maxReported
		} else {
			maxReported = clamped
		}
		lastEmit = now
		progressMu.Unlock()
		opts.onProgress(clamped, tot)
	}

	pool := newRoutePool(urls, winner, probeFailed, opts.failCooldown)

	if winner.body != nil {
		emitProgress(done, total, true)
		var streamErr error
		done, streamErr = streamFullBody(ctx, f, winner, done, total, opts.stallTimeout, func(cur int64) {
			emitProgress(cur, total, false)
		})
		winner.close()
		if streamErr == nil {
			if err := f.Close(); err != nil {
				return err
			}
			ok = true
			finalTotal := total
			if finalTotal == 0 {
				finalTotal = done
			}
			emitProgress(finalTotal, finalTotal, true)
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if total == 0 || done >= total || len(urls) <= 1 {
			return wrapDownloadError(winner.url, streamErr)
		}
		pool.markPermanent(winner.url)
	} else {
		winner.close()
		if total == 0 || done >= total {
			if err := f.Close(); err != nil {
				return err
			}
			ok = true
			finalTotal := total
			if finalTotal == 0 {
				finalTotal = done
			}
			emitProgress(finalTotal, finalTotal, true)
			return nil
		}
		emitProgress(done, total, true)
	}

	if err := downloadRangeChunks(ctx, f, urls, pool, done, total, opts, emitProgress); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	ok = true
	emitProgress(total, total, true)
	return nil
}

func streamFullBody(
	ctx context.Context,
	f *os.File,
	part *partResult,
	done, total int64,
	stallTimeout time.Duration,
	onProgress func(cur int64),
) (int64, error) {
	var watchErr atomic.Value
	var lastByte atomic.Int64
	lastByte.Store(time.Now().UnixNano())
	watchStop := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		ticker := time.NewTicker(watchdogTickInterval(stallTimeout, 0))
		defer ticker.Stop()
		for {
			select {
			case <-watchStop:
				return
			case <-ctx.Done():
				if part.cancel != nil {
					part.cancel()
				}
				return
			case now := <-ticker.C:
				if now.Sub(time.Unix(0, lastByte.Load())) >= stallTimeout {
					watchErr.Store(errDownloadStalled)
					if part.cancel != nil {
						part.cancel()
					}
					return
				}
			}
		}
	}()
	defer func() {
		close(watchStop)
		<-watchDone
	}()

	buf := make([]byte, 32*1024)
	for total == 0 || done < total {
		n, rerr := part.body.Read(buf)
		if n > 0 {
			lastByte.Store(time.Now().UnixNano())
			limit := int64(maxArchiveSize)
			if total > 0 {
				limit = total
			}
			if done+int64(n) > limit {
				return done, errSizeExceeded
			}
			if _, werr := f.WriteAt(buf[:n], done); werr != nil {
				return done, werr
			}
			done += int64(n)
			if onProgress != nil {
				onProgress(done)
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				if total > 0 && done < total {
					return done, errIncomplete
				}
				return done, nil
			}
			if we, ok := watchErr.Load().(error); ok && ctx.Err() == nil {
				return done, we
			}
			return done, rerr
		}
	}
	return done, nil
}

type downloadChunk struct {
	id    int
	start int64
	end   int64
}

func downloadRangeChunks(
	ctx context.Context,
	f *os.File,
	urls []string,
	pool *routePool,
	startOffset, total int64,
	opts kernelDownloadOptions,
	emitProgress func(cur, tot int64, force bool),
) error {
	var chunks []downloadChunk
	for id, start := 0, startOffset; start < total; id, start = id+1, start+opts.chunkSize {
		end := min(total, start+opts.chunkSize) - 1
		chunks = append(chunks, downloadChunk{id: id, start: start, end: end})
	}
	if len(chunks) == 0 {
		return nil
	}

	batchCtx, cancelBatch := context.WithCancel(ctx)
	defer cancelBatch()

	var (
		progMu    sync.Mutex
		completed = startOffset
		inFlight  = make(map[int]int64, opts.concurrency)
	)
	updateInFlight := func(id int, got int64) {
		progMu.Lock()
		if got < 0 {
			delete(inFlight, id)
		} else {
			inFlight[id] = got
		}
		sum := completed
		for _, n := range inFlight {
			sum += n
		}
		progMu.Unlock()
		emitProgress(sum, total, false)
	}
	markCompleted := func(id int, size int64) {
		progMu.Lock()
		delete(inFlight, id)
		completed += size
		sum := completed
		for _, n := range inFlight {
			sum += n
		}
		progMu.Unlock()
		emitProgress(sum, total, false)
	}

	work := make(chan downloadChunk, len(chunks))
	for _, ch := range chunks {
		work <- ch
	}
	close(work)

	var (
		errMu    sync.Mutex
		firstErr error
	)
	setErr := func(err error) {
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
			cancelBatch()
		}
		errMu.Unlock()
	}

	workers := min(opts.concurrency, len(chunks))
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range work {
				if batchCtx.Err() != nil {
					return
				}
				data, err := fetchChunkAdaptive(batchCtx, urls, pool, ch, total, opts, func(got int64) {
					updateInFlight(ch.id, got)
				})
				if err != nil {
					updateInFlight(ch.id, -1)
					setErr(err)
					return
				}
				if _, werr := f.WriteAt(data, ch.start); werr != nil {
					updateInFlight(ch.id, -1)
					setErr(werr)
					return
				}
				markCompleted(ch.id, int64(len(data)))
			}
		}()
	}
	wg.Wait()

	if firstErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return firstErr
	}
	return nil
}

func fetchChunkAdaptive(
	ctx context.Context,
	urls []string,
	pool *routePool,
	ch downloadChunk,
	total int64,
	opts kernelDownloadOptions,
	onBytes func(got int64),
) ([]byte, error) {
	routeErrs := make(map[string]error)
	for round := range opts.maxChunkRounds {
		if !pool.hasEligible() {
			break
		}
		if round > 0 {
			if err := sleepAbortable(ctx, opts.retryDelay*time.Duration(round)); err != nil {
				return nil, err
			}
		}
		tried := make(map[*routeState]bool)
		for {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			now := time.Now()
			route, targetURL, usingRedirect, eligible, usedCooldown := pool.pick(tried, now)
			if route == nil {
				break
			}
			if usedCooldown && round+1 < opts.maxChunkRounds && pool.hasWarmTried(tried, now) {
				break
			}
			tried[route] = true
			partTimeout := time.Duration(0)
			if eligible > 1 {
				partTimeout = opts.partTimeout
			}
			part, err := readPart(ctx, opts.client, targetURL, ch.start, ch.end, total, opts.stallTimeout, partTimeout, onBytes)
			if err == nil {
				data := part.data
				finalURL := part.finalURL
				part.close()
				pool.recordSuccess(route, finalURL)
				return data, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			routeErrs[route.url] = err
			pool.recordFailure(route, usingRedirect, err)
			if usingRedirect {
				delete(tried, route)
			}
		}
	}
	return nil, fmt.Errorf("%s: %s", downloadErrorPrefix, summarizeRouteErrors(urls, routeErrs))
}
