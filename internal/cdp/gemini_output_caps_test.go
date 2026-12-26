package cdp

import (
	"slices"
	"testing"
)

func TestGeminiProbeRevealsToolbarAndDismissesItsMenu(t *testing.T) {
	s := newFixtureSession(t, "about:blank")
	s.EnsureBase()
	if _, err := s.Evaluate(`(() => {
		document.body.innerHTML = '<input-container><textarea></textarea>' +
			'<button id="model" aria-haspopup="menu">自动</button>' +
			'<input-companion hidden><button id="trigger" aria-label="宽高比 3:4">尺寸</button></input-companion>' +
			'</input-container>';
		window.modelOpened = false;
		document.querySelector('#model').onclick = () => window.modelOpened = true;
		document.querySelector('textarea').onfocus = () => {
			setTimeout(() => document.querySelector('input-companion').hidden = false, 70);
		};
		document.querySelector('#trigger').onclick = () => {
			const menu = document.body.appendChild(document.createElement('div'));
			menu.setAttribute('role', 'menu');
			menu.onkeydown = ev => { if (ev.key === 'Escape') menu.remove(); };
			for (const size of ['1:1', '3:4', '4:3']) {
				const item = menu.appendChild(document.createElement('button'));
				item.setAttribute('role', 'menuitemradio');
				item.setAttribute('aria-label', '宽高比 ' + size);
				item.textContent = '选择';
			}
		};
	})()`); err != nil {
		t.Fatal(err)
	}
	// 只在测试表达式里替换站点名，浏览器始终留在隔离空白页。
	raw, err := s.EvaluateAsync(`(async () => {
		const location = { hostname: 'gemini.google.com' };
		return ` + geminiOutputCapsProbeJS + `;
	})()`)
	if err != nil {
		t.Fatal(err)
	}
	var caps rawOutputCapsProbe
	if err := ParseJSValue(raw, &caps); err != nil {
		t.Fatal(err)
	}
	if !caps.OK || caps.CurrentRatio != "3:4" || !slices.Equal(caps.Ratios, []string{"1:1", "3:4", "4:3"}) {
		t.Fatalf("caps = %+v", caps)
	}
	if !s.EvaluateBool(`!window.modelOpened && !document.querySelector('[role="menu"]')`) {
		t.Fatal("wrong control clicked or ratio overlay still open")
	}
}
