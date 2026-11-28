package strategy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/provider"
)

// Qianwen 千问策略。
type Qianwen struct{ base }

// Platform 平台名。
func (Qianwen) Platform() string { return provider.NameQianwen }

// HomeURL 千问入口（直连 qianwen.com，省去 tongyi.com 301 重定向与 ?ch=tongyi_redirect 参数）。
func (Qianwen) HomeURL() string { return provider.MustByID(provider.Qianwen).HomeURL }

// qianwenImageModeActive 快速同步检查千问当前是否仍处于「AI生图」模式（兼容上传参考图后比例按钮变灰禁用态）。
func qianwenImageModeActive(s *cdp.Session) (bool, error) {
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
		var btns = Array.from(document.querySelectorAll('button,[role="button"]'));
		return btns.some(function (el) {
			if (!shown(el)) return false;
			var lbl = norm(el.getAttribute && el.getAttribute('aria-label'));
			var txt = norm(el.innerText);
			var comb = lbl || txt;
			if (/^比例\s*\d+:\d+$/.test(txt) || /^比例\s*\d+:\d+$/.test(lbl)) return true;
			if (lbl === '参考图' || txt === '参考图') return true;
			if (lbl === 'AI生图' || txt === 'AI生图') {
				if (el.getAttribute('aria-pressed') === 'true' || el.getAttribute('aria-checked') === 'true' || el.getAttribute('aria-selected') === 'true') return true;
				if (el.querySelector && el.querySelector('[data-icon-type*="close"],[class*="close"]')) return true;
			}
			return /^AI生图\s*[×✕]$/.test(comb);
		});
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

// ensureQianwenImageMode 在千问输入区切换并确认进入「AI生图」模式；
// 支持冷加载等待、退出冲突模式（如 PPT创作/AI生视频）及窄窗口溢出到「更多」菜单的场景。
func ensureQianwenImageMode(s *cdp.Session) error {
	return ensureQianwenImageModeWithTimeout(s, 10000)
}

func ensureQianwenImageModeWithTimeout(s *cdp.Session, timeoutMs int) error {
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
		function isRatioBtn(el) {
			if (!shown(el)) return false;
			var t = norm(el.innerText || el.getAttribute('aria-label') || '');
			return /^比例\s*\d+:\d+$/.test(t);
		}
		function isRefImageBtn(el) {
			if (!shown(el)) return false;
			var lbl = norm(el.getAttribute && el.getAttribute('aria-label'));
			var txt = norm(el.innerText);
			return lbl === '参考图' || txt === '参考图';
		}
		function isAIActive(el) {
			if (!shown(el)) return false;
			var lbl = norm(el.getAttribute && el.getAttribute('aria-label'));
			var txt = norm(el.innerText);
			if (lbl !== 'AI生图' && txt !== 'AI生图' && !/^AI生图\s*[×✕]$/.test(txt)) return false;
			if (el.getAttribute('aria-pressed') === 'true' || el.getAttribute('aria-checked') === 'true' || el.getAttribute('aria-selected') === 'true') return true;
			if (/^AI生图\s*[×✕]$/.test(txt)) return true;
			return !!(el.querySelector && el.querySelector('[data-icon-type*="close"],[class*="close"]'));
		}
		function isAIButton(el) {
			if (!visible(el) || isAIActive(el)) return false;
			var lbl = norm(el.getAttribute && el.getAttribute('aria-label'));
			var txt = norm(el.innerText);
			return lbl === 'AI生图' || txt === 'AI生图';
		}
		function isImageModeActive() {
			var btns = Array.from(document.querySelectorAll('button,[role="button"]'));
			return btns.some(function (el) {
				return isAIActive(el) || isRatioBtn(el) || isRefImageBtn(el);
			});
		}
		function openMenus() {
			return Array.from(document.querySelectorAll('[role="menu"],[role="listbox"]')).filter(function (m) {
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
		function findInlineAIButton() {
			var preferred = Array.from(document.querySelectorAll('[data-overflow-placement="inline"] button[aria-label="AI生图"],[data-role="visible-capsule"] button[aria-label="AI生图"]')).find(isAIButton);
			if (preferred) return preferred;
			var exact = Array.from(document.querySelectorAll('button[aria-label="AI生图"],[role="button"][aria-label="AI生图"]')).find(isAIButton);
			if (exact) return exact;
			return Array.from(document.querySelectorAll('button,[role="button"]')).find(isAIButton) || null;
		}
		function findMenuAIButton() {
			var menus = openMenus();
			for (var i = 0; i < menus.length; i++) {
				var hit = Array.from(menus[i].querySelectorAll('[role="menuitem"],[role="menuitemcheckbox"],[role="menuitemradio"],button,[role="button"]')).find(isAIButton);
				if (hit) return hit;
			}
			return null;
		}
		function findOtherActiveCapsule() {
			var candidates = Array.from(document.querySelectorAll('[data-overflow-placement="inline"] button[aria-pressed="true"],[data-role="visible-capsule"] button[aria-pressed="true"],button[aria-pressed="true"]'));
			var comp = document.querySelector('[data-slate-editor="true"],textarea,[contenteditable="true"]');
			var cr = comp && comp.getBoundingClientRect ? comp.getBoundingClientRect() : null;
			return candidates.find(function (el) {
				if (!visible(el)) return false;
				if (el.getAttribute('aria-haspopup') === 'menu') return false;
				if (isAIActive(el) || isAIButton(el) || isRatioBtn(el) || isRefImageBtn(el)) return false;
				var lbl = norm(el.getAttribute('aria-label') || el.innerText);
				if (!lbl || lbl === '参考图' || lbl === '更多') return false;
				if (el.closest && (el.closest('[data-overflow-placement]') || el.closest('[data-role="visible-capsule"]') || el.closest('[data-chat-input-body]'))) return true;
				if (cr && el.getBoundingClientRect) {
					var br = el.getBoundingClientRect();
					if (Math.abs(br.top - cr.bottom) <= 140) return true;
				}
				return false;
			}) || null;
		}
		function findMoreTrigger() {
			return Array.from(document.querySelectorAll('button[aria-label="更多"][aria-haspopup="menu"],[role="button"][aria-label="更多"][aria-haspopup="menu"]')).find(visible) || null;
		}
		function hasLoginButton() {
			return Array.from(document.querySelectorAll('button,[role="button"],a')).some(function (el) {
				return visible(el) && /^(登录|立即登录|扫码登录|登录\/注册)$/.test(norm(el.innerText));
			});
		}
		if (isImageModeActive()) return JSON.stringify({ ok: true, already: true });
		var deadline = Date.now() + timeoutMs;
		var clicks = 0, lastClick = 0;
		var exits = 0, lastExit = 0;
		var moreOpens = 0, lastMoreOpen = 0;
		while (Date.now() < deadline) {
			if (isImageModeActive()) {
				await closeOpenMenus();
				return JSON.stringify({ ok: true });
			}
			var btn = findInlineAIButton() || findMenuAIButton();
			if (btn) {
				if (clicks < 3 && (clicks === 0 || Date.now() - lastClick >= 1500)) {
					await press(btn);
					clicks++;
					lastClick = Date.now();
				}
			} else {
				var other = findOtherActiveCapsule();
				if (other && exits < 2 && (exits === 0 || Date.now() - lastExit >= 1200)) {
					await press(other);
					exits++;
					lastExit = Date.now();
				} else if (!openMenus().length && !Array.from(document.querySelectorAll('[role="menu"][data-state="closed"],[role="listbox"][data-state="closed"]')).some(shown)) {
					var more = findMoreTrigger();
					if (more && moreOpens < 2 && (moreOpens === 0 || Date.now() - lastMoreOpen >= 1500)) {
						await press(more);
						moreOpens++;
						lastMoreOpen = Date.now();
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
		if (clicks === 0 && hasLoginButton() && !findMoreTrigger() && !findOtherActiveCapsule()) {
			return JSON.stringify({ ok: false, error: '请先登录千问账号' });
		}
		return JSON.stringify({ ok: false, error: clicks ? '点击千问「AI生图」后模式未生效' : '未找到千问「AI生图」入口' });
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
		return fmt.Errorf("进入千问 AI生图模式: %s", res.Error)
	}
	return nil
}

// EnsureImageMode 确认千问处于「AI生图」模式；已激活时零点击直接返回。
func (Qianwen) EnsureImageMode(s *cdp.Session) error {
	return ensureQianwenImageMode(s)
}

// CleanComposer 清理输入区后自动切入千问「AI生图」模式，确保生图/洗图/裂变稳定走图像管线。
func (q Qianwen) CleanComposer(s *cdp.Session) error {
	return q.base.cleanComposerWithMode(s, ensureQianwenImageMode)
}

// SetOutputRatio 在千问「AI生图」模式下切换原生「比例」菜单，避免方图/横图被默认 3:4 强行加边裁切。
// 上传参考图后千问会把比例按钮置为 disabled 锁定态：若已锁定为目标比例则立即零点击确认，避免无效等待与误判失活。
func (Qianwen) SetOutputRatio(s *cdp.Session, ratio string) (bool, string) {
	ratio = strings.TrimSpace(ratio)
	if s == nil || ratio == "" {
		return false, ""
	}
	arg, err := json.Marshal(ratio)
	if err != nil {
		return false, err.Error()
	}
	s.EnsureBase()
	for attempt := 0; attempt < 2; attempt++ {
		out, err := s.EvaluateAsync(`(async () => {
		var want = String(` + string(arg) + ` || '').trim();
		var wantAuto = /^(?:自动|自动比例|原比例|智能|智能比例)$/.test(want);
		if (!wantAuto && !/^\d+:\d+$/.test(want)) return JSON.stringify({ ok: false, error: '比例格式应为 4:3' });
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
		function norm(s) { return String(s || '').replace(/\s+/g, ' ').trim(); }
		function ratioOf(el) {
			if (!el) return '';
			var t = norm(el.innerText || el.getAttribute('aria-label') || '');
			var m = /^比例\s*(\d+:\d+|自动比例|自动|原比例|智能比例|智能)$/.exec(t);
			return m ? m[1] : '';
		}
		function findShownControl() {
			var all = Array.from(document.querySelectorAll('button,[role="button"]')).filter(function (el) {
				return shown(el) && ratioOf(el) !== '';
			});
			if (!all.length) return null;
			return all.find(function (el) { return el.getAttribute('aria-haspopup') === 'menu'; }) || all[0];
		}
		function findControl() {
			var all = Array.from(document.querySelectorAll('button,[role="button"]')).filter(function (el) {
				return visible(el) && ratioOf(el) !== '';
			});
			if (!all.length) return null;
			return all.find(function (el) { return el.getAttribute('aria-haspopup') === 'menu'; }) || all[0];
		}
		function findMenu() {
			return Array.from(document.querySelectorAll('[role="menu"],[role="listbox"]')).find(function (m) {
				if (m.getAttribute('data-state') === 'closed') return false;
				if (!visible(m)) return false;
				var txt = norm(m.innerText);
				var pairs = txt.match(/\b\d+:\d+\b/g) || [];
				return pairs.length >= 2;
			}) || null;
		}
		function hasClosingMenu() {
			return Array.from(document.querySelectorAll('[role="menu"][data-state="closed"],[role="listbox"][data-state="closed"]')).some(shown);
		}
		function findOption(menu) {
			if (!menu) return null;
			var roleItems = Array.from(menu.querySelectorAll('[role="menuitemcheckbox"],[role="menuitemradio"],[role="menuitem"],[role="option"]'));
			var hit = roleItems.find(function (el) { return visible(el) && norm(el.innerText) === want; });
			if (hit) return hit;
			var fallback = Array.from(menu.querySelectorAll('button,div'));
			return fallback.find(function (el) {
				return visible(el) && norm(el.innerText) === want && (el.tagName === 'BUTTON' || el.children.length <= 2);
			}) || null;
		}
		async function closeMenu(ctrl, waitNatural) {
			if (waitNatural) {
				// Radix 选中菜单项后会自动进入 300ms 退场动画，先等它自然收起，避免误点 ctrl 把菜单重新打开。
				for (var w = 0; w < 14 && (findMenu() || hasClosingMenu()); w++) {
					await new Promise(function (r) { setTimeout(r, 30); });
				}
				if (!findMenu()) return;
			}
			if (!findMenu()) return;
			try { document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); } catch (e) {}
			for (var i = 0; i < 6 && findMenu(); i++) {
				await new Promise(function (r) { setTimeout(r, 30); });
			}
			if (findMenu() && ctrl && visible(ctrl)) {
				try { await press(ctrl); } catch (e) {}
				for (var j = 0; j < 6 && findMenu(); j++) {
					await new Promise(function (r) { setTimeout(r, 30); });
				}
			}
			for (var k = 0; k < 12 && hasClosingMenu(); k++) {
				await new Promise(function (r) { setTimeout(r, 30); });
			}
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
		var deadline = Date.now() + 8000;
		var ctrl = null;
		while (Date.now() < deadline) {
			ctrl = findShownControl();
			if (ctrl) break;
			await new Promise(function (r) { setTimeout(r, 30); });
		}
		if (!ctrl) return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
		if (ratioOf(ctrl) === want) {
			if (findMenu() || hasClosingMenu()) await closeMenu(ctrl, false);
			return JSON.stringify({ ok: true, already: true });
		}
		if (!visible(ctrl)) {
			var unlockUntil = Math.min(deadline, Date.now() + 600);
			while (Date.now() < unlockUntil) {
				var cur = findShownControl();
				if (!cur) return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
				ctrl = cur;
				if (ratioOf(ctrl) === want) return JSON.stringify({ ok: true, already: true });
				if (visible(ctrl)) break;
				await new Promise(function (r) { setTimeout(r, 30); });
			}
			if (!visible(ctrl)) {
				return JSON.stringify({ ok: false, error: '千问上传参考图后比例已锁定为 ' + ratioOf(ctrl) + '，无法改为 ' + want });
			}
		}
		// 若上一个 Radix 菜单正在 300ms fade-out 退场，先等退场结束再开新菜单。
		while (Date.now() < deadline && hasClosingMenu()) {
			await new Promise(function (r) { setTimeout(r, 25); });
		}
		var lastError = '千问比例 ' + want + ' 未生效';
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
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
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
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
				}
				if (ctrl && ratioOf(ctrl) === want) {
					await closeMenu(ctrl, true);
					return JSON.stringify({ ok: true });
				}
				if (lastOpen === 0 || Date.now() - lastOpen >= 1000) {
					if (!await press(ctrl)) {
						if (!findShownControl()) {
							await closeMenu(null, false);
							return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
						}
						lastError = '无法点击千问比例入口';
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
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
				}
				lastError = '千问比例菜单未出现';
				continue;
			}
			await new Promise(function (r) { setTimeout(r, 25); });
			if (!findShownControl()) {
				await closeMenu(null, false);
				return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
			}
			if (!visible(menu)) {
				lastError = '千问比例菜单已关闭';
				continue;
			}
			var item = findOption(menu);
			if (!item) {
				if (!findShownControl()) {
					await closeMenu(null, false);
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
				}
				await closeMenu(ctrl, false);
				return JSON.stringify({ ok: false, error: '千问比例菜单没有 ' + want });
			}
			if (!await press(item)) {
				await closeMenu(ctrl, false);
				lastError = '无法点击千问比例 ' + want;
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
					return JSON.stringify({ ok: false, lostMode: true, error: '未找到千问比例入口' });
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
		if res.OK || !res.LostMode || attempt > 0 {
			return res.OK, res.Error
		}
		if err := ensureQianwenImageMode(s); err != nil {
			return false, err.Error()
		}
	}
	return false, "未找到千问比例入口"
}

// SendPrompt 发送前再次确认千问仍处于「AI生图」模式，防止上传附件或重绘切回普通对话。
func (q Qianwen) SendPrompt(s *cdp.Session, prompt string) error {
	return q.base.sendPromptWithMode(s, prompt, ensureQianwenImageMode, qianwenImageModeActive)
}
