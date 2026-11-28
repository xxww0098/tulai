package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"golang.org/x/net/publicsuffix"

	extbundle "github.com/xxww0098/tulai/extension"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/fingerprint"
)

// RenderedSession owns a separate browser process and its page. Its profile is
// retained so a user can sign in once and use that login in subsequent tasks.
type RenderedSession struct {
	process        *fingerprint.Process
	life           context.Context
	tab            context.Context
	target         string
	targetClosed   bool
	closeTab       context.CancelFunc
	closeAllocator context.CancelFunc
	releaseProfile func()
	getter         *HTTPGetter
	start          *url.URL
	assistant      *downloadAssistant
	markers        extbundle.DownloadAddonMarkers

	mu        sync.RWMutex
	pageURL   *url.URL
	pageIP    netip.Addr
	docURL    *url.URL
	docIP     netip.Addr
	documents map[string]renderedDocument
	startIP   netip.Addr
	frozen    bool
	expected  string
	closed    sync.Once
	done      chan struct{}
	doneOnce  sync.Once
}

type renderedDocument struct {
	url *url.URL
	ip  netip.Addr
}

// OpenRendered opens rawURL, or a blank page if it is empty, in a dedicated browser.
// ctx bounds startup; the caller must close the returned session.
func OpenRendered(ctx context.Context, profileDir, rawURL, proxy string, headless bool) (*RenderedSession, error) {
	return openRendered(ctx, profileDir, rawURL, proxy, headless, browser.ConfigDir())
}

func openRendered(ctx context.Context, profileDir, rawURL, proxy string, headless bool, runtimeDir string) (*RenderedSession, error) {
	return openRenderedWithAssistant(ctx, profileDir, rawURL, proxy, headless, runtimeDir, nil)
}

func openRenderedWithAssistant(ctx context.Context, profileDir, rawURL, proxy string, headless bool, runtimeDir string, handler DownloadRequest) (*RenderedSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if QzoneURLHasCredentials(strings.TrimSpace(rawURL)) {
		return nil, errors.New("QQ 相册网址包含登录令牌，请移除后重试")
	}
	if strings.TrimSpace(proxy) != "" {
		return nil, errors.New("浏览器下载暂不支持代理，无法安全校验代理解析的目标地址")
	}
	var start *url.URL
	var err error
	if strings.TrimSpace(rawURL) != "" {
		start, err = crawlInputURL(rawURL)
		if err != nil || start.User != nil {
			return nil, errors.New("浏览器地址必须是不含账号密码的 HTTP / HTTPS 地址")
		}
	}
	if !filepath.IsAbs(profileDir) {
		return nil, errors.New("下载浏览器目录必须是绝对路径")
	}
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建下载浏览器目录: %w", err)
	}
	profileDir, err = filepath.EvalSymlinks(profileDir)
	if err != nil {
		return nil, fmt.Errorf("定位下载浏览器目录: %w", err)
	}
	release, err := acquireRenderedProfile(profileDir)
	if err != nil {
		return nil, err
	}
	var collisionRoots []string
	if filepath.Base(profileDir) == "DownloadBrowser" {
		collisionRoots = append(collisionRoots, filepath.Join(filepath.Dir(profileDir), "BrowserData", "Fingerprint"))
		_ = EnsureDownloadBrowserBookmarks(profileDir)
	}
	if strings.TrimSpace(runtimeDir) != "" {
		collisionRoots = append(collisionRoots, filepath.Join(runtimeDir, "BrowserData", "Fingerprint"))
	}
	options := fingerprint.Options{Profile: profileDir, Headless: headless, DirectNetwork: true, CollisionRoots: collisionRoots}
	var assistant *downloadAssistant
	if handler != nil {
		var addon string
		assistant, addon, err = startDownloadAssistant(profileDir, handler)
		if err != nil {
			release()
			return nil, fmt.Errorf("准备下载助手: %w", err)
		}
		options.Addons = []string{addon}
	}
	process, err := fingerprint.Start(ctx, runtimeDir, options, nil)
	if err != nil {
		assistant.close()
		release()
		return nil, err
	}
	life, closeTab := context.WithCancel(process.Context())
	tab := fingerprint.PageContext(life, process, process.Page)
	closeAlloc := func() { process.Close() }
	getter := NewHTTPGetter("")
	getter.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	transport := getter.client.Transport.(*http.Transport)
	transport.DialContext = safeDownloadDial
	transport.DisableKeepAlives = true
	var markers extbundle.DownloadAddonMarkers
	if assistant != nil {
		markers = assistant.markers
	}
	s := &RenderedSession{
		process: process, life: life, tab: tab, target: process.Page,
		closeTab: closeTab, closeAllocator: closeAlloc, releaseProfile: release,
		getter: getter, start: start, assistant: assistant, markers: markers,
		documents: map[string]renderedDocument{}, done: make(chan struct{}),
	}
	if assistant != nil {
		assistant.mu.Lock()
		assistant.session = s
		assistant.mu.Unlock()
	}
	if start != nil {
		if literal, parseErr := netip.ParseAddr(start.Hostname()); parseErr == nil {
			s.startIP = literal.Unmap()
		}
	}
	unsubscribe := process.Subscribe(func(event fingerprint.Event) {
		if event.Event == "closed" {
			s.mu.Lock()
			delete(s.documents, event.Target)
			active := event.Target == s.target
			if active {
				s.targetClosed = true
				s.pageURL, s.pageIP = nil, netip.Addr{}
				s.docURL, s.docIP = nil, netip.Addr{}
				s.start, s.startIP, s.expected = nil, netip.Addr{}, ""
			}
			s.mu.Unlock()
			if active {
				go s.reconcileClosedTarget(event.Target)
			}
			return
		}
		if event.Event != "document" {
			return
		}
		var response struct{ URL, IP string }
		if json.Unmarshal(event.Data, &response) != nil {
			return
		}
		u, parseErr := crawlURL(nil, response.URL)
		ip, ipErr := netip.ParseAddr(strings.Trim(response.IP, "[]"))
		if parseErr != nil {
			u = nil
		}
		if ipErr != nil {
			ip = netip.Addr{}
		}
		s.mu.Lock()
		s.documents[event.Target] = renderedDocument{url: u, ip: ip.Unmap()}
		if event.Target == s.target {
			s.docURL, s.docIP = u, ip.Unmap()
			if !s.frozen && !s.startIP.IsValid() && u != nil && sameOrigin(s.start, u) {
				s.startIP = ip.Unmap()
			}
		}
		s.mu.Unlock()
	})
	context.AfterFunc(life, unsubscribe)
	context.AfterFunc(process.Context(), s.markClosed)
	if start != nil {
		if err := s.run(ctx, navigateDownloadPage(start)); err != nil {
			s.Close()
			return nil, fmt.Errorf("打开下载浏览器: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		s.Close()
		return nil, err
	}
	s.mu.Lock()
	s.frozen = true
	s.mu.Unlock()
	return s, nil
}

func navigateDownloadPage(target *url.URL) fingerprint.Action {
	params := map[string]any{"url": tuchongBrowserEntry(target), "recoverInterrupted": true}
	if pinterestHost(target) && (target.EscapedPath() == "" || target.EscapedPath() == "/") {
		// The guide opens this landing page for the user to browse or sign in.
		params["wait"] = "commit"
		if target.Scheme == "https" && strings.EqualFold(target.Host, "pinterest.com") {
			home := *target
			home.Host, home.Path = "www.pinterest.com", "/"
			params["url"] = home.String()
		}
	}
	return fingerprint.ActionFunc(func(ctx context.Context) error {
		var result struct{ ReplacementURL string }
		err := cdp.Execute(ctx, "Page.navigate", params, &result)
		if err != nil || result.ReplacementURL == "" {
			return err
		}
		landed, err := crawlURL(nil, result.ReplacementURL)
		if err != nil || landed.User != nil || !sameRenderedSite(target, landed) {
			return errors.New("网页导航被中断，浏览器未打开目标站点，请重试")
		}
		return nil
	})
}

// OpenTarget changes the target while no capture or download is running.
func (s *RenderedSession) OpenTarget(ctx context.Context, rawURL string) error {
	if QzoneURLHasCredentials(strings.TrimSpace(rawURL)) {
		return errors.New("QQ 相册网址包含登录令牌，请移除后重试")
	}
	start, err := crawlInputURL(rawURL)
	if err != nil || start.User != nil {
		return errors.New("浏览器地址必须是不含账号密码的 HTTP / HTTPS 地址")
	}
	if err := s.ensureActiveTab(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.pageURL, s.pageIP = nil, netip.Addr{}
	s.expected = ""
	s.start, s.docURL, s.docIP, s.startIP, s.frozen = start, nil, netip.Addr{}, netip.Addr{}, false
	if literal, parseErr := netip.ParseAddr(start.Hostname()); parseErr == nil {
		s.startIP = literal.Unmap()
	}
	s.mu.Unlock()
	err = s.run(ctx, page.BringToFront(), navigateDownloadPage(start))
	s.mu.Lock()
	s.frozen = true
	if err != nil {
		s.start, s.docURL, s.docIP, s.startIP = nil, nil, netip.Addr{}, netip.Addr{}
	}
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("打开下载网址: %w", err)
	}
	return nil
}

func (s *RenderedSession) activeTab() context.Context {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	tab := s.tab
	s.mu.RUnlock()
	return tab
}

func (s *RenderedSession) startURL() *url.URL {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	start := s.start
	s.mu.RUnlock()
	return start
}

func (s *RenderedSession) switchTargetLocked(targetID string) {
	if s.target == targetID && s.tab != nil && !s.targetClosed {
		return
	}
	parent := s.life
	if parent == nil && s.process != nil {
		parent = s.process.Context()
	}
	s.target = targetID
	s.targetClosed = false
	s.tab = fingerprint.PageContext(parent, s.process, targetID)
	if s.documents != nil {
		doc := s.documents[targetID]
		s.docURL, s.docIP = doc.url, doc.ip
	} else {
		s.docURL, s.docIP = nil, netip.Addr{}
	}
}

func (s *RenderedSession) reconcileClosedTarget(closedTarget string) {
	if s == nil || s.process == nil || !s.process.Alive() {
		s.markClosed()
		return
	}
	parent := s.life
	if parent == nil {
		parent = s.process.Context()
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	var targets struct {
		Infos []struct {
			ID   string `json:"targetId"`
			Type string `json:"type"`
		} `json:"targetInfos"`
	}
	if err := s.process.Call(ctx, "", "Target.getTargets", nil, &targets); err != nil {
		s.markClosed()
		return
	}
	var fallback string
	for _, info := range targets.Infos {
		if info.Type == "page" && info.ID != "" && info.ID != closedTarget {
			fallback = info.ID
		}
	}
	if fallback == "" {
		s.markClosed()
		return
	}
	s.mu.Lock()
	if s.target == closedTarget && s.targetClosed {
		s.switchTargetLocked(fallback)
	}
	s.mu.Unlock()
}

func (s *RenderedSession) ensureActiveTab(ctx context.Context) error {
	if !s.Alive() {
		return errors.New("下载浏览器已关闭，请重新打开")
	}
	s.mu.RLock()
	tab := s.tab
	closed := s.targetClosed
	s.mu.RUnlock()
	if !closed && tab != nil && tab.Err() == nil {
		return nil
	}
	var targets struct {
		Infos []struct {
			ID   string `json:"targetId"`
			Type string `json:"type"`
		} `json:"targetInfos"`
	}
	if err := s.process.Call(ctx, "", "Target.getTargets", nil, &targets); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("下载浏览器已关闭，请重新打开")
	}
	var fallback string
	for _, info := range targets.Infos {
		if info.Type == "page" && info.ID != "" {
			fallback = info.ID
		}
	}
	if fallback == "" {
		s.markClosed()
		return errors.New("下载浏览器已关闭，请重新打开")
	}
	s.mu.Lock()
	if s.targetClosed || s.tab == nil || s.tab.Err() != nil {
		s.switchTargetLocked(fallback)
	}
	s.mu.Unlock()
	return nil
}

// Close stops only the browser process owned by this session and keeps its profile.
func (s *RenderedSession) Close() {
	if s == nil {
		return
	}
	s.markClosed()
	s.closed.Do(func() {
		if s.closeTab != nil {
			s.closeTab()
		}
		if s.closeAllocator != nil {
			s.closeAllocator()
		}
		if s.getter != nil {
			s.getter.CloseIdleConnections()
		}
		s.assistant.close()
		if s.releaseProfile != nil {
			s.releaseProfile()
		}
	})
}

func (s *RenderedSession) markClosed() {
	if s != nil && s.done != nil {
		s.doneOnce.Do(func() { close(s.done) })
	}
}

// Alive reports whether the dedicated browser session is still open.
func (s *RenderedSession) Alive() bool {
	if s == nil || s.process == nil || !s.process.Alive() || s.done == nil {
		return false
	}
	if s.life != nil && s.life.Err() != nil {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// Done closes when the dedicated browser or its last page closes.
func (s *RenderedSession) Done() <-chan struct{} { return s.done }

// PageURL is the URL of the last successfully captured page; credentials are removed.
func (s *RenderedSession) PageURL() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.pageURL == nil {
		return ""
	}
	return pageReferer(s.pageURL)
}

// Focus brings the dedicated Fingerprint download browser window to the front.
func (s *RenderedSession) Focus(ctx context.Context) error {
	if s == nil {
		return errors.New("下载浏览器已关闭，请重新打开")
	}
	if err := s.ensureActiveTab(ctx); err != nil {
		return err
	}
	return s.run(ctx, page.BringToFront())
}

// Getter returns the streaming downloader associated with the captured page.
func (s *RenderedSession) Getter() Getter { return s }

func (s *RenderedSession) run(ctx context.Context, actions ...fingerprint.Action) error {
	s.mu.RLock()
	tab := s.tab
	s.mu.RUnlock()
	return runRendered(ctx, tab, actions...)
}

func runRendered(ctx, tab context.Context, actions ...fingerprint.Action) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if tab == nil {
		return errors.New("下载浏览器已关闭，请重新打开")
	}
	op, cancel := context.WithTimeout(tab, 45*time.Second)
	stop := context.AfterFunc(ctx, cancel)
	defer func() { stop(); cancel() }()
	err := fingerprint.Run(op, actions...)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func sameRenderedSite(start, current *url.URL) bool {
	if start == nil || current == nil || (start.Scheme == "https" && current.Scheme != "https") {
		return false
	}
	if sameOrigin(start, current) {
		return true
	}
	a, b := start.Hostname(), current.Hostname()
	if start.User == nil && (strings.EqualFold(a, "xhslink.com") || strings.EqualFold(a, "www.xhslink.com") ||
		strings.EqualFold(a, "xhslink.cn") || strings.EqualFold(a, "www.xhslink.cn")) &&
		((start.Scheme == "https" && (start.Port() == "" || start.Port() == "443")) ||
			(start.Scheme == "http" && (start.Port() == "" || start.Port() == "80"))) {
		_, note := xiaohongshuNoteID(current)
		return note
	}
	if strings.EqualFold(a, "500px.me") && is500pxChinaPage(start) && is500pxChinaPage(current) && current.Scheme == "https" &&
		(strings.EqualFold(b, "500px.com.cn") || strings.EqualFold(b, "www.500px.com.cn")) {
		return true
	}
	if isRajceAlbum(start) {
		return current.Scheme == "https" && isRajceAlbum(current) && rajceSameAlbum(start, current)
	}
	if isYiwugouProduct(start) && isYiwugouProduct(current) {
		return current.Scheme == "https" && yiwugouProductID(start) == yiwugouProductID(current)
	}
	if isKuaishouPost(start) && isKuaishouPost(current) {
		return current.Scheme == "https" && kuaishouPostID(start) == kuaishouPostID(current)
	}
	if isDouyinContent(start) && isDouyinContent(current) {
		return current.Scheme == "https" && douyinContentID(start) == douyinContentID(current)
	}
	if ref := archDailyPageRef(start); ref.id != "" && ref == archDailyPageRef(current) &&
		strings.HasSuffix(strings.ToLower(start.Hostname()), "archdaily.cn") &&
		strings.HasSuffix(strings.ToLower(current.Hostname()), "archdaily.com") {
		return current.Scheme == "https"
	}
	pinterestTarget := ""
	switch strings.TrimPrefix(strings.ToLower(a), "www.") {
	case "pinterest.fr":
		pinterestTarget = "fr.pinterest.com"
	case "pinterest.de":
		pinterestTarget = "de.pinterest.com"
	case "pinterest.co.uk":
		pinterestTarget = "uk.pinterest.com"
	}
	if pinterestTarget != "" && strings.EqualFold(b, pinterestTarget) && current.Scheme == "https" &&
		isPinterestPage(start) && pinterestPageRef(start) == pinterestPageRef(current) {
		return true
	}
	if net.ParseIP(a) != nil || net.ParseIP(b) != nil || strings.EqualFold(a, "localhost") || strings.EqualFold(b, "localhost") {
		return false
	}
	x, errX := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(a))
	y, errY := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(b))
	if errX == nil && errY == nil && start.User == nil && current.User == nil && current.Scheme == "https" &&
		((x == "twitter.com" && y == "x.com") || (x == "x.com" && y == "twitter.com")) &&
		(current.Port() == "" || current.Port() == "443") {
		return true
	}
	return errX == nil && errY == nil && x == y
}

func renderedLockFile(profileDir string) (*os.File, error) {
	name := filepath.Join(profileDir, ".tulai-rendered.lock")
	if info, err := os.Lstat(name); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("下载浏览器锁文件不是普通文件")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开下载浏览器锁: %w", err)
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("下载浏览器锁文件不是普通文件")
	}
	return f, nil
}
