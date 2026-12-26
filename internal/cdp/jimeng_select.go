package cdp

// JimengToolbarControlJS 定位旧版下拉框及新版由按钮展开的同名工具栏控件。
const JimengToolbarControlJS = `
	function findGen(trace) {
		// 首屏会同时保留静态预览和可交互工具栏；旧版没有 data-interactive。
		const selector = '[data-testid="dreamina.generator"]';
		const gen = document.querySelector(selector + '[data-interactive="true"]') ||
			document.querySelector(selector + ':not([data-interactive])');
		trace?.match('生图工具栏', selector, null, gen);
		return gen;
	}
	function findCombobox(gen, ariaLabel, isShown = shown, trace) {
		if (!gen) return null;
		const selector = '[role="combobox"],button[aria-label]';
		const nodes = Array.from(gen.querySelectorAll(selector));
		const hit = nodes.find(el => norm(el.getAttribute('aria-label')) === ariaLabel && isShown(el));
		trace?.match('工具栏「' + ariaLabel + '」', selector, nodes.length, hit);
		return hit || null;
	}
`

// JimengSelectJS 在任务、积分和输出规格探测的页面脚本中选择并回读即梦工具栏选项。
const JimengSelectJS = `
	async function ensureCombobox(ariaLabel, want, deadline, trace) {
		const readBox = () => findCombobox(findGen(), ariaLabel, shown, trace);
		const readValue = box => norm(box && (box.innerText || box.textContent));
		const matches = box => textMatchesToken(readValue(box), want);
		const menus = '.lv-select-popup,[role="listbox"]';
		const controlledPanel = box => {
			const id = box.getAttribute('aria-controls');
			return id && document.getElementById(id);
		};
		const containsMenu = box => (box.getAttribute('aria-expanded') === 'true' && shown(controlledPanel(box))) ||
			Array.from(box.querySelectorAll(menus)).some(shown);
		const title = '即梦「' + ariaLabel + '」';
		const initial = readBox();
		if (!initial) return { ok: false, error: '未找到' + title + '下拉框' };
		if (matches(initial) && !containsMenu(initial)) return { ok: true, already: true };

		function optionLabel(opt) {
			if (opt.tagName === 'BUTTON' && opt.getAttribute('aria-label')) {
				return norm(opt.getAttribute('aria-label').split('·')[0]);
			}
			const label = opt.querySelector('[class*="option-main-"] [class*="option-label-"]') ||
				Array.from(opt.querySelectorAll('[class*="option-label-"]')).find(el => /(?:^|\s)option-label-/.test(classStr(el)));
			const text = label ? (label.innerText || label.textContent) : (opt.innerText || opt.textContent || opt.getAttribute('aria-label'));
			return norm(String(text || '').trim().split('\n')[0]);
		}
		function listFor(popup) {
			return popup && (popup.querySelector('[role="listbox"]') || popup.querySelector('[class^="scroll-"]') || popup);
		}

		await closePopups();
		const names = new Set();
		const wantedLabel = norm(want).toLowerCase();
		let opened = false, found = false, clicked = false;
		let openAfter = 0, groupAfter = 0, pickAfter = 0, lastList = null;
		try {
			while (Date.now() < deadline) {
				const box = readBox();
				if (matches(box) && (clicked || !containsMenu(box))) break;
				const owned = box && controlledPanel(box);
				const popup = box && (openAfter > 0 || box.getAttribute('aria-expanded') === 'true') &&
					(shown(owned) ? owned : Array.from(document.querySelectorAll(menus)).filter(shown).pop());
				if (popup) {
					opened = true;
					// 推荐列表之外的 Seedream 型号在独立浮层中，只读当前分组 aria-controls 指向的面板。
					const group = ariaLabel === '模型' && /^seedream\s/.test(wantedLabel) &&
						popup.querySelector('[data-selector-option="group"][data-selector-group="seed_image_group"]');
					const submenu = group && group.getAttribute('aria-expanded') === 'true' && controlledPanel(group);
					const list = listFor(shown(submenu) ? submenu : popup);
					const selector = box.tagName === 'BUTTON' && owned ? 'button[aria-label],[role="option"]' : '[role="option"]';
					const candidates = Array.from(list.querySelectorAll(selector));
					const options = candidates.filter(item => item.getAttribute('data-selector-pin') == null &&
						item.getAttribute('data-selector-option') !== 'group' && shown(item));
					const opt = options.find(item => {
						const label = optionLabel(item);
						if (label && names.size < 8) names.add(label.slice(0, 36));
						if (label.toLowerCase() !== wantedLabel && norm(item.getAttribute('aria-label')).toLowerCase() !== wantedLabel) return false;
						found = true;
						return visible(item) && !/(?:^|\s)lv-select-option-disabled(?:\s|$)/.test(classStr(item));
					});
					trace?.match('「' + ariaLabel + '」目标选项', selector, candidates.length, opt);
					if (opt) {
						if (Date.now() >= pickAfter) {
							if (await press(opt) !== false) clicked = true;
							pickAfter = Date.now() + 1800;
							openAfter = pickAfter;
						}
					} else if (group && !shown(submenu)) {
						if (visible(group) && group.getAttribute('aria-expanded') !== 'true' && Date.now() >= groupAfter) {
							await press(group);
							groupAfter = Date.now() + 1500;
							names.clear();
						}
					} else if (options.length && list.clientHeight > 0 && list.scrollHeight > list.clientHeight) {
						// 虚拟列表只挂载附近的行。从顶部逐屏查找，已展开的菜单保留到选项加载完成。
						if (list !== lastList && list.scrollTop > 0) list.scrollTop = 0;
						else if (list.scrollTop + list.clientHeight < list.scrollHeight) {
							list.scrollTop = Math.min(list.scrollHeight - list.clientHeight, list.scrollTop + list.clientHeight);
						}
					}
					lastList = list;
				} else if (box && visible(box) && box.getAttribute('aria-expanded') !== 'true' && Date.now() >= openAfter) {
					await press(box);
					openAfter = Date.now() + 2000;
				}
				await sleep(50);
			}
		} finally {
			const box = readBox();
			if (box && box.tagName === 'BUTTON' && box.getAttribute('aria-expanded') === 'true') await press(box);
			await closePopups();
		}
		const finalBox = readBox();
		if (matches(finalBox) && !containsMenu(finalBox)) return { ok: true };
		let why = '下拉菜单未展开';
		if (clicked) why = '已点击选项，工具栏未确认切换';
		else if (found) why = '目标选项不可选';
		else if (opened) why = '菜单中未找到目标选项';
		const seen = names.size ? '，菜单中可见 ' + Array.from(names).join('、') : '';
		return { ok: false, error: '切换' + title + '为 ' + want + ' 失败（' + why + '，当前显示 ' + (readValue(finalBox).slice(0, 60) || '未知') + seen + '）' };
	}
`
