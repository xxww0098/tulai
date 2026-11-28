package download

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"

	extbundle "github.com/xxww0098/tulai/extension"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/fingerprint"
)

// OpenRenderedAssisted enables the download button in the dedicated browser.
func OpenRenderedAssisted(ctx context.Context, profileDir, rawURL string, headless bool, handler DownloadRequest) (*RenderedSession, error) {
	return openRenderedWithAssistant(ctx, profileDir, rawURL, "", headless, browser.ConfigDir(), handler)
}

func hasHashRoute(raw string) bool {
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil {
		return strings.HasPrefix(u.Fragment, "/") || strings.HasPrefix(u.Fragment, "!")
	}
	return false
}

func renderedURLMatches(rawURL, observed string, start *url.URL, allowSearchAlias bool) bool {
	if observed == rawURL {
		return true
	}
	if start != nil && !hasHashRoute(rawURL) && !hasHashRoute(observed) {
		if got, err := crawlInputURL(observed); err == nil && got.String() == start.String() {
			return true
		}
	}
	if allowSearchAlias && (pinterestSearchURLMatches(rawURL, observed) || temuSearchURLMatches(rawURL, observed)) {
		return true
	}
	if !allowSearchAlias && start != nil && isTemuSearch(start) && temuSearchURLMatches(rawURL, observed) {
		return true
	}
	return false
}

func isTemuVerificationPath(p string) bool {
	if p == "/bgn_verification.html" {
		return true
	}
	trimmed := strings.TrimPrefix(p, "/")
	locale, rest, ok := strings.Cut(trimmed, "/")
	if !ok || rest != "bgn_verification.html" || len(locale) < 2 || len(locale) > 8 {
		return false
	}
	for _, r := range locale {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-') {
			return false
		}
	}
	return true
}

func (s *RenderedSession) downloadMarkers() extbundle.DownloadAddonMarkers {
	if s != nil {
		if s.markers.HostAttr != "" && s.markers.RequestAttr != "" && s.markers.SnapshotAttr != "" {
			return s.markers
		}
		if s.assistant != nil {
			m := s.assistant.markers
			if m.HostAttr != "" && m.RequestAttr != "" && m.SnapshotAttr != "" {
				return m
			}
		}
	}
	return extbundle.DefaultDownloadAddonMarkers()
}

// BindCurrent selects the tab whose download button was clicked without reloading it.
func (s *RenderedSession) BindCurrent(ctx context.Context, rawURL, marker string) error {
	if !downloadRequestMarker.MatchString(marker) {
		return errors.New("当前网页的下载请求无效，请重新点击下载")
	}
	return s.bindPage(ctx, rawURL, marker)
}

func (s *RenderedSession) BindOpenPage(ctx context.Context, rawURL string) error {
	return s.bindPage(ctx, rawURL, "")
}

func (s *RenderedSession) bindPage(ctx context.Context, rawURL, marker string) error {
	start, err := crawlInputURL(rawURL)
	if err != nil || start.User != nil || QzoneURLHasCredentials(rawURL) {
		return errors.New("当前网址无效或包含登录令牌，请移除后重试")
	}
	if !s.Alive() {
		return errors.New("下载浏览器已关闭，请重新打开")
	}
	matches := func(observed string) bool {
		return renderedURLMatches(rawURL, observed, start, marker == "")
	}
	var targets struct {
		Infos []struct {
			ID   string `json:"targetId"`
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"targetInfos"`
	}
	if err := s.process.Call(ctx, "", "Target.getTargets", nil, &targets); err != nil {
		return err
	}
	var selected string
	var selectedURL string
	script := `({url:location.href})`
	if marker != "" {
		markers := s.downloadMarkers()
		selector := fmt.Sprintf("[%s][%s]", markers.HostAttr, markers.RequestAttr)
		script = fmt.Sprintf(`({url:location.href,match:Array.from(document.querySelectorAll(%q)).some(el=>el.getAttribute(%q)===%q)})`, selector, markers.RequestAttr, marker)
	}
	probeTarget := func(targetID string) (bool, error) {
		tab := fingerprint.PageContext(s.life, s.process, targetID)
		var state struct {
			URL   string
			Match bool
		}
		err := runRendered(ctx, tab, fingerprint.Evaluate(script, &state))
		if err == nil && matches(state.URL) && (marker == "" || state.Match) {
			if selected != "" {
				return false, errors.New("有多个标签页符合该网址，请在目标页点击「下载到 tulai」")
			}
			selected, selectedURL = targetID, state.URL
			return true, nil
		}
		return false, nil
	}
	var fallbackIDs []string
	for _, target := range targets.Infos {
		if target.Type != "page" {
			continue
		}
		if !matches(target.URL) {
			fallbackIDs = append(fallbackIDs, target.ID)
			continue
		}
		if _, err := probeTarget(target.ID); err != nil {
			return err
		}
	}
	if selected == "" && ctx.Err() == nil && len(fallbackIDs) > 0 {
		// Target.getTargets reads Playwright's cached page.url(), which can briefly
		// lag behind SPA pushState/replaceState updates. Probe remaining tabs live.
		for _, targetID := range fallbackIDs {
			if _, err := probeTarget(targetID); err != nil {
				return err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if selected == "" {
		if marker != "" {
			return errors.New("网页已切换或关闭，请在目标页面重新点击下载")
		}
		s.mu.RLock()
		explicitlyOpened := s.expected == "" && s.start != nil && s.start.String() == start.String()
		s.mu.RUnlock()
		if explicitlyOpened && !isPinterestSearch(start) {
			return nil
		}
		return errors.New("下载浏览器中未找到该网页，请打开填写的网址。若站点要求登录或验证，请处理后返回目标页")
	}
	s.mu.Lock()
	s.switchTargetLocked(selected)
	doc := s.documents[selected]
	s.start = start
	s.expected = selectedURL
	s.pageURL, s.pageIP = nil, netip.Addr{}
	s.docURL, s.docIP, s.startIP, s.frozen = doc.url, doc.ip, netip.Addr{}, true
	if doc.url != nil && sameOrigin(start, doc.url) {
		s.startIP = doc.ip
	}
	if literal, parseErr := netip.ParseAddr(start.Hostname()); parseErr == nil {
		s.startIP = literal.Unmap()
	}
	s.mu.Unlock()
	return nil
}
