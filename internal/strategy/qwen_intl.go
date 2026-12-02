package strategy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/provider"
)

// QwenIntl 千问国际（https://chat.qwen.ai/）策略。
type QwenIntl struct{ base }

// QwenIntlWash opens the official editor before selecting Create Image, which disables new attachments.
type QwenIntlWash struct{ QwenIntl }

var errQwenIntlUploadDisabled = errors.New("千问国际网页显示「上传附件」不可用，本次洗图未提交")

func (QwenIntlWash) HomeURL() string { return QwenIntl{}.HomeURL() + "?inputFeature=image_edit" }

func (q QwenIntlWash) CleanComposer(s *cdp.Session) error {
	if !s.EvaluateBool(`location.pathname === '/' && new URL(location.href).searchParams.get('inputFeature') === 'image_edit' && !document.querySelector('.chat-user-message')`) {
		if err := s.Navigate(q.HomeURL()); err != nil {
			return err
		}
	}
	// The guest composer mounts first on navigation. Its attachment menu is disabled.
	deadline := time.Now().Add(15 * time.Second)
	for {
		state, err := s.LoginState()
		if err != nil {
			return err
		}
		if state == "in" {
			break
		}
		if state == "challenge" || time.Now().After(deadline) {
			return errors.New("千问国际图片编辑器尚未确认登录，请核对账号")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := s.WaitForSelector(".mode-select-open", 12*time.Second); err != nil {
		return fmt.Errorf("打开千问国际图片编辑入口: %w", err)
	}
	if active, err := qwenIntlImageModeActive(s); err != nil {
		return err
	} else if active {
		if err := s.Click(".mode-select-current-mode-close"); err != nil {
			return fmt.Errorf("打开千问国际参考图上传入口: %w", err)
		}
	}
	return q.base.CleanComposer(s)
}

func (q QwenIntlWash) UploadFiles(s *cdp.Session, files []string) error {
	deadline := time.Now().Add(8 * time.Second)
	for {
		err := q.base.uploadFiles(s, files, true)
		if err == nil {
			break
		}
		if !errors.Is(err, errQwenIntlUploadDisabled) || time.Now().After(deadline) {
			return err
		}
		// The editor can replace a disabled guest menu after restoring the account's model.
		_, _ = s.Evaluate(`document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true}))`)
		time.Sleep(350 * time.Millisecond)
	}
	before, err := qwenIntlWashPreviews(s)
	if err != nil {
		return err
	}
	if len(before) != len(files) {
		return fmt.Errorf("千问国际编辑器只确认 %d/%d 张参考图，本次洗图未提交", len(before), len(files))
	}
	if err := q.EnsureImageMode(s); err != nil {
		return err
	}
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		after, err := qwenIntlWashPreviews(s)
		if err != nil {
			return err
		}
		if slices.Equal(before, after) {
			return nil
		}
		time.Sleep(80 * time.Millisecond)
	}
	return errors.New("千问国际切换生成图像后参考图已变化，本次洗图未提交")
}

func qwenIntlWashPreviews(s *cdp.Session) ([]string, error) {
	out, err := s.Evaluate(`Array.from(document.querySelectorAll('.message-input-column-file .vision-item-container img,.message-input-column-file .file-item img')).filter(im => im.complete && im.naturalWidth > 0 && im.getBoundingClientRect().width > 0).map(im => im.currentSrc || im.src)`)
	if err != nil {
		return nil, err
	}
	var urls []string
	err = cdp.ParseJSValue(out, &urls)
	return urls, err
}

// Platform 平台名。
func (QwenIntl) Platform() string { return provider.NameQwenIntl }

// HomeURL 千问国际入口。
func (QwenIntl) HomeURL() string { return provider.MustByID(provider.QwenIntl).HomeURL }

// qwenIntlImageModeActive 快速同步检查千问国际当前是否仍处于「Create Image / 生成图像」模式。
func qwenIntlImageModeActive(s *cdp.Session) (bool, error) {
	if s == nil {
		return true, nil
	}
	out, err := s.Evaluate(`(() => {
		function norm(v) { return String(v || '').replace(/\s+/g, ' ').trim(); }
		function shown(el) {
			if (!el || !el.isConnected) return false;
			if (el.closest && el.closest('[aria-hidden="true"]')) return false;
			var r = el.getBoundingClientRect ? el.getBoundingClientRect() : { width: 0, height: 0 };
			if (r.width <= 5 || r.height <= 5) return false;
			var st = getComputedStyle(el);
			return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity) > 0.05;
		}
		var badge = Array.from(document.querySelectorAll('.mode-select-current-mode')).find(shown);
		if (badge && /^(?:Create Image|Image Generation|生成图像|生成圖像)(?:\s|$)/i.test(norm(badge.innerText || badge.textContent))) return true;
		var sub = Array.from(document.querySelectorAll('.message-input-subconfig-visible-item .qwen-chat-v2-dropdown-menu-select,.message-input-column-footer .qwen-chat-v2-dropdown-menu-select')).filter(shown);
		return sub.some(function (el) { return /^\d+:\d+$/.test(norm(el.innerText || el.textContent)); });
	})()`)
	if err != nil {
		return false, err
	}
	var active bool
	if err := cdp.ParseJSValue(out, &active); err != nil {
		return false, err
	}
	return active, nil
}

// ensureQwenIntlImageMode 在千问国际输入区切换并确认进入「Create Image / 生成图像」模式。
func ensureQwenIntlImageMode(s *cdp.Session) error {
	return ensureQwenIntlImageModeWithTimeout(s, 10000)
}

func ensureQwenIntlImageModeWithTimeout(s *cdp.Session, timeoutMs int) error {
	if s == nil {
		return nil
	}
	if timeoutMs <= 0 {
		timeoutMs = 10000
	}
	s.EnsureBase()
	out, err := s.EvaluateAsync(`(async () => {
		var timeoutMs = ` + fmt.Sprintf("%d", timeoutMs) + `;
		function norm(v) { return String(v || '').replace(/\s+/g, ' ').trim(); }
		function shown(el) {
			if (!el || !el.isConnected) return false;
			if (el.closest && el.closest('[aria-hidden="true"]')) return false;
			var r = el.getBoundingClientRect ? el.getBoundingClientRect() : { width: 0, height: 0 };
			if (r.width <= 5 || r.height <= 5) return false;
			var st = getComputedStyle(el);
			return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity) > 0.05;
		}
		function visible(el) {
			if (!shown(el)) return false;
			var st = getComputedStyle(el);
			return st.pointerEvents !== 'none' && !el.disabled && el.getAttribute('aria-disabled') !== 'true';
		}
		async function press(el) {
			if (!el || !el.isConnected) return false;
			if (typeof window.tulaiClick === 'function') {
				try { if (await window.tulaiClick(el)) return true; } catch (e) {}
			}
			if (!el.isConnected) return false;
			try {
				if (typeof el.focus === 'function') el.focus();
				var r = el.getBoundingClientRect ? el.getBoundingClientRect() : { left: 0, top: 0, width: 0, height: 0 };
				var opts = { bubbles: true, cancelable: true, button: 0, buttons: 1, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2 };
				if (typeof PointerEvent === 'function') {
					el.dispatchEvent(new PointerEvent('pointerdown', Object.assign({ pointerId: 1, pointerType: 'mouse', isPrimary: true }, opts)));
				}
				el.dispatchEvent(new MouseEvent('mousedown', opts));
				if (typeof PointerEvent === 'function') {
					el.dispatchEvent(new PointerEvent('pointerup', Object.assign({ pointerId: 1, pointerType: 'mouse', isPrimary: true }, opts)));
				}
				el.dispatchEvent(new MouseEvent('mouseup', opts));
				el.click();
				return true;
			} catch (e) { return false; }
		}
		function isCreateImageLabel(text) {
			return /^(?:Create Image|Image Generation|生成图像|生成圖像)(?:\s|$)/i.test(norm(text));
		}
		function activeModeBadge() {
			return Array.from(document.querySelectorAll('.mode-select-current-mode')).find(shown) || null;
		}
		function isImageModeActive() {
			var badge = activeModeBadge();
			if (badge && isCreateImageLabel(badge.innerText || badge.textContent)) return true;
			var sub = Array.from(document.querySelectorAll('.message-input-subconfig-visible-item .qwen-chat-v2-dropdown-menu-select,.message-input-column-footer .qwen-chat-v2-dropdown-menu-select')).filter(shown);
			return sub.some(function (el) { return /^\d+:\d+$/.test(norm(el.innerText || el.textContent)); });
		}
		function openMenus() {
			return Array.from(document.querySelectorAll('div[role="menu"].qwen-chat-v2-dropdown-menu-popup,[role="menu"],[role="listbox"]')).filter(function (m) {
				return m.getAttribute('data-state') !== 'closed' && visible(m);
			});
		}
		async function closeOpenMenus() {
			if (!openMenus().length) return;
			try { document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); } catch (e) {}
			for (var i = 0; i < 6 && openMenus().length; i++) {
				await new Promise(function (r) { setTimeout(r, 25); });
			}
		}
		function findMenuCreateImageItem() {
			var menus = openMenus();
			for (var i = 0; i < menus.length; i++) {
				var items = Array.from(menus[i].querySelectorAll('[role="menuitem"],.qwen-chat-v2-dropdown-menu-item,button,[role="button"]'));
				var hit = items.find(function (el) { return visible(el) && isCreateImageLabel(el.innerText || el.textContent); });
				if (hit) return hit;
			}
			return null;
		}
		function findModeTrigger() {
			var exact = Array.from(document.querySelectorAll('.mode-select-open,[role="button"][aria-label="Select Mode"],[role="button"][aria-label="选择模式"],button[aria-label="Select Mode"],button[aria-label="选择模式"]')).find(visible);
			if (exact) return exact;
			return null;
		}
		function hasLoginWall() {
			if (Array.from(document.querySelectorAll('.user-menu-btn,.sidebar-user .user-profile-desktop,.user-img')).some(visible)) return false;
			if (Array.from(document.querySelectorAll('.header-right-auth-button')).some(visible)) return true;
			return Array.from(document.querySelectorAll('button,[role="button"],a')).some(function (el) {
				return visible(el) && /^(Log in|Sign in|登录|立即登录)$/i.test(norm(el.innerText));
			});
		}
		if (isImageModeActive()) return JSON.stringify({ ok: true, already: true });
		var deadline = Date.now() + timeoutMs;
		var clicks = 0, lastClick = 0;
		var opens = 0, lastOpen = 0;
		var closes = 0, lastClose = 0;
		while (Date.now() < deadline) {
			if (isImageModeActive()) {
				await closeOpenMenus();
				return JSON.stringify({ ok: true });
			}
			var item = findMenuCreateImageItem();
			if (item) {
				if (clicks < 3 && (clicks === 0 || Date.now() - lastClick >= 1400)) {
					await press(item);
					clicks++;
					lastClick = Date.now();
				}
			} else {
				var badge = activeModeBadge();
				var closeBtn = badge && !isCreateImageLabel(badge.innerText || badge.textContent)
					? badge.querySelector('.mode-select-current-mode-close,button,[role="button"]')
					: null;
				if (closeBtn && visible(closeBtn) && closes < 2 && (closes === 0 || Date.now() - lastClose >= 1100)) {
					await press(closeBtn);
					closes++;
					lastClose = Date.now();
				} else if (!openMenus().length) {
					var trigger = findModeTrigger();
					if (trigger && opens < 3 && (opens === 0 || Date.now() - lastOpen >= 1400)) {
						await press(trigger);
						opens++;
						lastOpen = Date.now();
					}
				}
			}
			await new Promise(function (r) { setTimeout(r, 30); });
		}
		if (isImageModeActive()) {
			await closeOpenMenus();
			return JSON.stringify({ ok: true });
		}
		await closeOpenMenus();
		if (clicks === 0 && opens === 0 && hasLoginWall()) {
			return JSON.stringify({ ok: false, error: '请先登录千问国际账号' });
		}
		return JSON.stringify({ ok: false, error: clicks ? '点击千问国际「生成图像」后模式未生效' : '未找到千问国际「生成图像」入口' });
	})()`)
	if err != nil {
		return err
	}
	var res struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := cdp.ParseJSValue(out, &res); err != nil {
		return err
	}
	if !res.OK {
		if res.Error == "" {
			res.Error = "模式未生效"
		}
		return fmt.Errorf("进入千问国际生成图像模式: %s", res.Error)
	}
	return nil
}

// EnsureImageMode 确认千问国际处于「Create Image / 生成图像」模式。
func (QwenIntl) EnsureImageMode(s *cdp.Session) error {
	return ensureQwenIntlImageMode(s)
}

// CleanComposer 清理输入区后自动切入千问国际「Create Image / 生成图像」模式。
func (q QwenIntl) CleanComposer(s *cdp.Session) error {
	return q.base.cleanComposerWithMode(s, ensureQwenIntlImageMode)
}

// SetOutputRatio 在千问国际「Create Image / 生成图像」模式下切换原生比例下拉菜单。
// 冷加载时页面异步水合可能短暂重置掉「生成图像」模式，检测到入口脱离 DOM 时会自动重进图像模式并重试。
func (QwenIntl) SetOutputRatio(s *cdp.Session, ratio string) (bool, string) {
	ratio = strings.TrimSpace(ratio)
	if s == nil || ratio == "" {
		return false, ""
	}
	arg, err := json.Marshal(ratio)
	if err != nil {
		return false, err.Error()
	}
	s.EnsureBase()
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			if err := ensureQwenIntlImageMode(s); err != nil {
				return false, err.Error()
			}
		}
		out, err := s.EvaluateAsync(`(async () => {
		var rawWant = String(` + string(arg) + ` || '').trim();
		var wantAuto = /^(?:auto|自动|自动比例)$/i.test(rawWant);
		var want = wantAuto ? 'auto' : rawWant;
		var fastMiss = ` + fmt.Sprintf("%t", attempt == 0) + `;
		if (!wantAuto && !/^\d+:\d+$/.test(want)) return JSON.stringify({ ok: false, error: '比例格式应为 4:3' });
		function norm(v) { return String(v || '').replace(/\s+/g, ' ').trim(); }
		function shown(el) {
			if (!el || !el.isConnected) return false;
			if (el.closest && el.closest('[aria-hidden="true"]')) return false;
			var r = el.getBoundingClientRect ? el.getBoundingClientRect() : { width: 0, height: 0 };
			if (r.width <= 5 || r.height <= 5) return false;
			var st = getComputedStyle(el);
			return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity) > 0.05;
		}
		function visible(el) {
			if (!shown(el)) return false;
			var st = getComputedStyle(el);
			return st.pointerEvents !== 'none' && !el.disabled && el.getAttribute('aria-disabled') !== 'true';
		}
		function ratioOf(el) {
			if (!el) return '';
			var t = norm(el.innerText || el.textContent || '');
			var m = /^(\d+:\d+)$/.exec(t);
			if (m) return m[1];
			if (/^(?:auto|自动)$/i.test(t)) return 'auto';
			return '';
		}
		function hasImageBadge() {
			return Array.from(document.querySelectorAll('.mode-select-current-mode')).some(function (el) {
				return shown(el) && /^(?:Create Image|Image Generation|生成图像|生成圖像)(?:\s|$)/i.test(norm(el.innerText || el.textContent));
			});
		}
		function findShownControl() {
			var selectors = '.message-input-subconfig-visible-item .qwen-chat-v2-dropdown-menu-select,.message-input-column-footer .qwen-chat-v2-dropdown-menu-select';
			var all = Array.from(document.querySelectorAll(selectors)).filter(function (el) {
				return shown(el) && ratioOf(el) !== '';
			});
			return all[0] || null;
		}
		function findControl() {
			var selectors = '.message-input-subconfig-visible-item .qwen-chat-v2-dropdown-menu-select,.message-input-column-footer .qwen-chat-v2-dropdown-menu-select';
			var all = Array.from(document.querySelectorAll(selectors)).filter(function (el) {
				return visible(el) && ratioOf(el) !== '';
			});
			return all[0] || null;
		}
		function findMenu() {
			return Array.from(document.querySelectorAll('div[role="menu"].qwen-chat-v2-dropdown-menu-popup,[role="menu"],[role="listbox"]')).find(function (m) {
				if (m.getAttribute('data-state') === 'closed') return false;
				if (!visible(m)) return false;
				var txt = norm(m.innerText || m.textContent);
				var pairs = txt.match(/\b\d+:\d+\b/g) || [];
				return pairs.length >= 2;
			}) || null;
		}
		function hasClosingMenu() {
			return Array.from(document.querySelectorAll('[role="menu"][data-state="closed"],[role="listbox"][data-state="closed"]')).some(shown);
		}
		function findOption(menu) {
			if (!menu) return null;
			var items = Array.from(menu.querySelectorAll('[role="menuitem"],[role="option"],.qwen-chat-v2-dropdown-menu-item'));
			return items.find(function (el) {
				if (!visible(el)) return false;
				var txt = norm(el.innerText || el.textContent);
				return want === 'auto' ? /^(?:auto|自动|自动比例)$/i.test(txt) : txt === want;
			}) || null;
		}
		async function press(el) {
			if (!el || !el.isConnected) return false;
			if (typeof window.tulaiClick === 'function') {
				try { if (await window.tulaiClick(el)) return true; } catch (e) {}
			}
			if (!el.isConnected) return false;
			try {
				if (typeof el.focus === 'function') el.focus();
				var r = el.getBoundingClientRect ? el.getBoundingClientRect() : { left: 0, top: 0, width: 0, height: 0 };
				var opts = { bubbles: true, cancelable: true, button: 0, buttons: 1, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2 };
				if (typeof PointerEvent === 'function') {
					el.dispatchEvent(new PointerEvent('pointerdown', Object.assign({ pointerId: 1, pointerType: 'mouse', isPrimary: true }, opts)));
				}
				el.dispatchEvent(new MouseEvent('mousedown', opts));
				if (typeof PointerEvent === 'function') {
					el.dispatchEvent(new PointerEvent('pointerup', Object.assign({ pointerId: 1, pointerType: 'mouse', isPrimary: true }, opts)));
				}
				el.dispatchEvent(new MouseEvent('mouseup', opts));
				el.click();
				return true;
			} catch (e) { return false; }
		}
		async function closeMenu(ctrl, waitNatural) {
			if (waitNatural) {
				for (var w = 0; w < 12 && (findMenu() || hasClosingMenu()); w++) {
					await new Promise(function (r) { setTimeout(r, 25); });
				}
				if (!findMenu()) return;
			}
			if (!findMenu()) return;
			try { document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); } catch (e) {}
			for (var i = 0; i < 6 && findMenu(); i++) {
				await new Promise(function (r) { setTimeout(r, 25); });
			}
			if (findMenu() && ctrl && visible(ctrl)) {
				try { await press(ctrl); } catch (e) {}
				await new Promise(function (r) { setTimeout(r, 40); });
			}
		}
		var ctrl = findShownControl();
		if (!ctrl && fastMiss && !hasImageBadge()) {
			return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
		}
		var deadline = Date.now() + 8000;
		while (!ctrl && Date.now() < deadline) {
			ctrl = findShownControl();
			if (ctrl) break;
			await new Promise(function (r) { setTimeout(r, 30); });
		}
		if (!ctrl) return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
		if (ratioOf(ctrl) === want) {
			if (findMenu()) await closeMenu(ctrl, false);
			return JSON.stringify({ ok: true, already: true });
		}
		if (!visible(ctrl)) {
			var unlockUntil = Math.min(deadline, Date.now() + 600);
			while (Date.now() < unlockUntil) {
				var cur = findShownControl();
				if (!cur) return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
				ctrl = cur;
				if (ratioOf(ctrl) === want) return JSON.stringify({ ok: true, already: true });
				if (visible(ctrl)) break;
				await new Promise(function (r) { setTimeout(r, 30); });
			}
			if (!visible(ctrl)) {
				return JSON.stringify({ ok: false, error: '千问国际上传参考图后比例已锁定为 ' + ratioOf(ctrl) + '，无法改为 ' + want });
			}
		}
		while (Date.now() < deadline && hasClosingMenu()) {
			await new Promise(function (r) { setTimeout(r, 25); });
		}
		var lastError = '千问国际比例 ' + want + ' 未生效';
		for (var round = 0; round < 3 && Date.now() < deadline; round++) {
			var liveCtrl = findControl();
			if (liveCtrl) ctrl = liveCtrl;
			else {
				var shownCtrl = findShownControl();
				if (shownCtrl && ratioOf(shownCtrl) === want) {
					await closeMenu(shownCtrl, true);
					return JSON.stringify({ ok: true });
				}
				if (!ctrl || !ctrl.isConnected) {
					await closeMenu(null, false);
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
				}
			}
			if (ctrl && ratioOf(ctrl) === want) {
				await closeMenu(ctrl, true);
				return JSON.stringify({ ok: true });
			}
			var menu = findMenu();
			var openUntil = Math.min(deadline, Date.now() + 2400);
			var lastOpen = 0;
			while (!menu && Date.now() < openUntil) {
				liveCtrl = findControl();
				if (liveCtrl) ctrl = liveCtrl;
				else if (!ctrl || !ctrl.isConnected) {
					await closeMenu(null, false);
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
				}
				if (ctrl && ratioOf(ctrl) === want) {
					await closeMenu(ctrl, true);
					return JSON.stringify({ ok: true });
				}
				if (lastOpen === 0 || Date.now() - lastOpen >= 1000) {
					if (!await press(ctrl)) {
						if (!findShownControl()) {
							await closeMenu(null, false);
							return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
						}
						lastError = '无法点击千问国际比例入口';
						break;
					}
					lastOpen = Date.now();
				}
				await new Promise(function (r) { setTimeout(r, 30); });
				menu = findMenu();
			}
			if (!menu) {
				if (!findShownControl()) {
					await closeMenu(null, false);
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
				}
				lastError = '千问国际比例菜单未出现';
				continue;
			}
			await new Promise(function (r) { setTimeout(r, 25); });
			if (!findShownControl()) {
				await closeMenu(null, false);
				return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
			}
			if (!visible(menu)) {
				lastError = '千问国际比例菜单已关闭';
				continue;
			}
			var item = findOption(menu);
			if (!item) {
				if (!findShownControl()) {
					await closeMenu(null, false);
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
				}
				await closeMenu(ctrl, false);
				return JSON.stringify({ ok: false, error: '千问国际比例菜单没有 ' + want });
			}
			if (!await press(item)) {
				await closeMenu(ctrl, false);
				lastError = '无法点击千问国际比例 ' + want;
				continue;
			}
			var confirmUntil = Math.min(deadline, Date.now() + 1800);
			while (Date.now() < confirmUntil) {
				var again = findShownControl();
				if (again && ratioOf(again) === want) {
					await closeMenu(again, true);
					return JSON.stringify({ ok: true });
				}
				if (!again && (!ctrl || !ctrl.isConnected)) {
					await closeMenu(null, false);
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问国际比例入口' });
				}
				await new Promise(function (r) { setTimeout(r, 30); });
			}
			await closeMenu(findControl(), false);
		}
		await closeMenu(findControl(), false);
		return JSON.stringify({ ok: false, error: lastError });
	})()`)
		if err != nil {
			return false, err.Error()
		}
		var res struct {
			OK       bool   `json:"ok"`
			Error    string `json:"error"`
			LostMode bool   `json:"lostMode"`
		}
		if err := cdp.ParseJSValue(out, &res); err != nil {
			return false, err.Error()
		}
		if res.OK || !res.LostMode {
			return res.OK, res.Error
		}
	}
	return false, "未找到千问国际比例入口"
}

// SendPrompt 发送前确认千问国际仍处于「Create Image / 生成图像」模式。
func (q QwenIntl) SendPrompt(s *cdp.Session, prompt string) error {
	return q.base.sendPromptWithMode(s, prompt, ensureQwenIntlImageMode, qwenIntlImageModeActive)
}

func (q QwenIntlWash) SendPrompt(s *cdp.Session, prompt string) error {
	if err := q.QwenIntl.SendPrompt(s, prompt); err != nil {
		return err
	}
	_, _ = s.Evaluate(fmt.Sprintf("window.__tulaiRememberIntlWash(%q)", prompt))
	return nil
}

// WaitForResult 等待千问国际结果，断页重开时始终回到 https://chat.qwen.ai/c/<id>，不回退国内站。
func (QwenIntl) WaitForResult(s *cdp.Session, timeout time.Duration) ([]Result, error) {
	return waitForResultFor(s, provider.NameQwenIntl, timeout, nil)
}

func (QwenIntlWash) WaitForResult(s *cdp.Session, timeout time.Duration) ([]Result, error) {
	return waitForResultFor(s, provider.NameQwenIntl, timeout, &washResultOptions{})
}

// FetchResultBytes 千问国际优先去掉 OSS 缩略图处理参数拉取原图，签名绑定参数时回退原始地址。
func (q QwenIntl) FetchResultBytes(s *cdp.Session, raw string) ([]byte, error) {
	return q.base.fetchResultCandidates(s, stripOSSProcessURL(raw), raw)
}

func stripOSSProcessURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.RawQuery == "" {
		return raw
	}
	q := u.Query()
	if !q.Has("x-oss-process") {
		return raw
	}
	q.Del("x-oss-process")
	u.RawQuery = q.Encode()
	return u.String()
}
