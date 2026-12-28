package strategy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	extbundle "github.com/xxww0098/tulai/extension"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
)

// ErrWashWaitTimeout is returned only after a submitted batch yielded no results.
var ErrWashWaitTimeout = errors.New("等待豆包批量洗图结果超时")

// ErrWashNeedsReview allows saving individually proven SourceIndex values, but
// the remaining sources must not be resubmitted as if they produced nothing.
var ErrWashNeedsReview = errors.New("豆包已确认接收本批，部分结果无法确认，请在原对话核对后再重试")

var errWashReplyPending = errors.New("豆包会话显示本轮仍在生成")

var (
	errWashUploadRejected   = errors.New("豆包拒绝接收本批附件")
	washAttachBaseTimeout   = 30 * time.Second
	washAttachActiveTimeout = 50 * time.Second
	washAttachSliceTimeout  = 5 * time.Second
	washAttachToastSettle   = 600 * time.Millisecond
	washAttachRetrySettle   = 1000 * time.Millisecond
)

// 图格完成可能只表示一组图已经出现。少图时等回复操作栏和所有图格连续稳定，
// 再读一次会话；读取期间页面若有变化，丢弃这次核对，继续等本轮结果。
const doubaoShortReplySettle = 8 * time.Second

type doubaoShortReply struct {
	key, here       string
	expect, replies int
	since           time.Time
	checked         []Result
	err             error
}

func (r *doubaoShortReply) settled(live liveShot, total int, key string, now time.Time) bool {
	n := len(live.Images)
	if n == 0 || n >= total || !live.Done || live.Busy || live.Pending || !live.Bar ||
		live.Replies == 0 || live.Expect > n || live.Reason != "images-ready" {
		*r = doubaoShortReply{}
		return false
	}
	if key != r.key || live.Here != r.here || live.Replies != r.replies || live.Expect != r.expect || r.since.IsZero() {
		*r = doubaoShortReply{key: key, here: live.Here, replies: live.Replies, expect: live.Expect, since: now}
	}
	return now.Sub(r.since) >= doubaoShortReplySettle
}

func DoubaoWashPrompt(instruction string, names []string) string {
	var prompt strings.Builder
	prompt.WriteString(instruction)
	fmt.Fprintf(&prompt, "\n请将以上 %d 张图片分别进行洗图，严格按照附件顺序依次生成 %d 张独立结果图，每张结果只对应同位置的原图。不要拼图、合并或遗漏。", len(names), len(names))
	prompt.WriteString("\n本批次仅使用本条消息新上传的以下附件，忽略历史消息中的图片。每张结果只能引用对应的当前附件：")
	for i, name := range names {
		fmt.Fprintf(&prompt, "\n第 %d 张：%s", i+1, name)
	}
	return prompt.String()
}

// PrepareWashBatch gives the native file chooser unique names, including for
// sources with the same basename. Keep them readable until the attempt ends.
func (d *Doubao) PrepareWashBatch(files, names []string) (func(), error) {
	if len(files) != len(names) {
		return nil, errors.New("豆包源图和附件数量不一致")
	}
	dir, err := os.MkdirTemp("", "tulai-wash-")
	if err != nil {
		return nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	for i, path := range files {
		if !filepath.IsLocal(names[i]) || filepath.Base(names[i]) != names[i] {
			cleanup()
			return nil, errors.New("无效的豆包附件名")
		}
		if err := stageWashFile(path, filepath.Join(dir, names[i])); err != nil {
			cleanup()
			return nil, err
		}
	}
	d.washNames, d.washDir = names, dir
	return cleanup, nil
}

func stageWashFile(path, dest string) error {
	// A hard link avoids copying large inputs on the same volume. Copy from
	// the file handle for other volumes, shares and symbolic links.
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && os.Link(path, dest) == nil {
		return nil
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	return errors.Join(err, out.Close())
}

func (d Doubao) UploadFiles(s *cdp.Session, files []string) error {
	if len(d.washNames) == 0 {
		return d.base.UploadFiles(s, files)
	}
	s.EnsureBase()
	// 当豆包文件选择框支持 multiple（或尚未预挂载）时，一次性提交整批源图让浏览器并发上传到 TOS。
	// 不支持多选或整批未确认时，先清干净残留附件再回退逐张上传，避免重复叠传。
	if len(d.washNames) > 1 && s.EvaluateBool(`(() => {
		const input = document.querySelector('input[type="file"][data-testid="upload-file-input"]') || document.querySelector('input[type="file"]');
		return !input || !!input.multiple;
	})()`) {
		paths := make([]string, len(d.washNames))
		for i, name := range d.washNames {
			paths[i] = filepath.Join(d.washDir, name)
		}
		captureDoubaoUploadToastBaseline(s)
		if err := chooseUpload(s, paths, false); err == nil {
			checkErr := checkWashAttachmentsSet(s, d.washNames, true)
			if checkErr == nil {
				return nil
			}
			if s.Ctx().Err() != nil {
				return checkErr
			}
			if errors.Is(checkErr, errWashUploadRejected) {
				_ = clearWashAttachments(s)
				return checkErr
			}
			if !clearWashAttachments(s) {
				return checkErr
			}
		} else {
			if diag, diagErr := s.Evaluate(`window.tulaiUploadAncestorDiagnostic ? tulaiUploadAncestorDiagnostic() : ""`); diagErr == nil && diag != "" {
				logging.Log.Debugf("豆包批量上传诊断: %s", diag)
			}
			if !strings.Contains(err.Error(), "不支持多选") && !clearWashAttachments(s) {
				return err
			}
		}
	}
	// Some Doubao file choosers accept just one file at a time. Verify each
	// attachment in the composer before selecting the next one for this message.
	for i, name := range d.washNames {
		captureDoubaoUploadToastBaseline(s)
		if err := chooseUpload(s, []string{filepath.Join(d.washDir, name)}, false); err != nil {
			if diag, diagErr := s.Evaluate(`window.tulaiUploadAncestorDiagnostic ? tulaiUploadAncestorDiagnostic() : ""`); diagErr == nil && diag != "" {
				logging.Log.Debugf("豆包逐张上传诊断: %s", diag)
			}
			return err
		}
		if err := checkWashAttachments(s, d.washNames[:i+1], true); err != nil {
			return err
		}
	}
	return nil
}

type doubaoAttachmentFileInput struct {
	TestID   string `json:"testid"`
	Multiple bool   `json:"multiple"`
	Files    int    `json:"files"`
	InScope  bool   `json:"inScope"`
}

type doubaoAttachmentStatus struct {
	HasComposer    bool                        `json:"hasComposer"`
	HasScope       bool                        `json:"hasScope"`
	ScopeTag       string                      `json:"scopeTag"`
	CardCount      int                         `json:"cardCount"`
	DocCardCount   int                         `json:"docCardCount"`
	MatchedCount   int                         `json:"matchedCount"`
	UnnamedCount   int                         `json:"unnamedCount"`
	UploadingCount int                         `json:"uploadingCount"`
	ProgressSample []string                    `json:"progressSample"`
	RetryCount     int                         `json:"retryCount"`
	Busy           bool                        `json:"busy"`
	ToastCode      string                      `json:"toastCode"`
	FileInputs     []doubaoAttachmentFileInput `json:"fileInputs"`
}

func captureDoubaoUploadToastBaseline(s *cdp.Session) {
	if s == nil {
		return
	}
	_, _ = s.Evaluate(`(() => {
		` + doubaoPagePrelude() + `
		const page = window.__tulaiWashPage;
		window.__tulaiDoubaoUploadToastBaseline = new Set(page && typeof page.uploadToastNodes === 'function' ? page.uploadToastNodes(document) : []);
		return 1;
	})()`)
}

func washUploadToastReason(code string) string {
	switch code {
	case "format":
		return "图片格式不受支持"
	case "size_or_dim":
		return "图片尺寸过小或体积超过限制"
	case "max_count":
		return "图片数量超过当前限制"
	case "upload_failed":
		return "部分文件上传或解析失败"
	case "clear_first":
		return "需要先清空当前输入区附件"
	default:
		return "上传被页面拒收"
	}
}

func formatProgressSample(samples []string) string {
	if len(samples) == 0 {
		return ""
	}
	return "（" + strings.Join(samples, "/") + "）"
}

func logDoubaoAttachmentDiagnostic(prefix string, expected int, st doubaoAttachmentStatus) {
	inputs := make([]string, 0, len(st.FileInputs))
	for _, inp := range st.FileInputs {
		inputs = append(inputs, fmt.Sprintf("{testid=%s,multi=%t,files=%d,inScope=%t}", inp.TestID, inp.Multiple, inp.Files, inp.InScope))
	}
	logging.Log.Debugf("%s：期望 %d 张，输入区 %d 张卡（全页 %d，匹配 %d，无名 %d，上传中 %d%s，失败 %d，busy=%t，hasComposer=%t，hasScope=%t，scopeTag=%s，toast=%s，fileInputs=[%s]）",
		prefix, expected, st.CardCount, st.DocCardCount, st.MatchedCount, st.UnnamedCount,
		st.UploadingCount, formatProgressSample(st.ProgressSample), st.RetryCount, st.Busy,
		st.HasComposer, st.HasScope, st.ScopeTag, st.ToastCode, strings.Join(inputs, ","))
}

// clearWashAttachments 在多选批量上传部分失败后清理输入区残留附件，确认归零后才允许回退逐张上传。
func clearWashAttachments(s *cdp.Session) bool {
	out, err := s.EvaluateAsync(`(async () => {
		` + doubaoPagePrelude() + `
		const page = window.__tulaiWashPage;
		const scopeCount = () => (page && typeof page.attachmentCount === 'function')
			? page.attachmentCount(document)
			: ((page && typeof page.attachmentNames === 'function') ? page.attachmentNames(document).length : 0);
		const docCount = () => {
			if (page && typeof page.attachmentStatus === 'function') return page.attachmentStatus(document).docCardCount;
			return Array.from(document.querySelectorAll('[data-testid="attachment-image-card"]')).filter(el => {
				const r = el.getBoundingClientRect ? el.getBoundingClientRect() : { width: 0, height: 0 };
				const st = getComputedStyle(el);
				return r.width > 5 && r.height > 5 && st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity || '1') > 0.05;
			}).length;
		};
		if (scopeCount() === 0) return docCount() === 0;
		const deadline = Date.now() + 4000;
		for (let round = 0; round < 3 && Date.now() < deadline; round++) {
			if (page && typeof page.removeButtons === 'function' && typeof page.composer === 'function') {
				for (let step = 0; step < 20 && Date.now() < deadline; step++) {
					const buttons = page.removeButtons(document, page.composer(document));
					if (!buttons.length) break;
					const btn = buttons[0];
					try {
						if (typeof btn.click === 'function') btn.click();
						else if (typeof btn.dispatchEvent === 'function') btn.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
					} catch (e) {}
					await new Promise(resolve => setTimeout(resolve, 30));
					if (scopeCount() === 0 && docCount() === 0) return true;
				}
			}
			if (typeof window.tulaiCleanComposer === 'function') {
				try { await window.tulaiCleanComposer(); } catch (e) {}
			}
			const waitUntil = Math.min(deadline, Date.now() + 800);
			while (Date.now() < waitUntil) {
				if (scopeCount() === 0 && docCount() === 0) return true;
				await new Promise(resolve => setTimeout(resolve, 40));
			}
		}
		return scopeCount() === 0 && docCount() === 0;
	})()`)
	return err == nil && out == "true"
}

func checkWashAttachmentsSet(s *cdp.Session, names []string, wait bool) error {
	return waitWashAttachments(s, names, false, wait)
}

func checkWashAttachments(s *cdp.Session, names []string, wait bool) error {
	return waitWashAttachments(s, names, true, wait)
}

func waitWashAttachments(s *cdp.Session, names []string, exactOrder bool, wait bool) error {
	expected, _ := json.Marshal(names)
	timeoutMsg := fmt.Sprintf("豆包输入区未确认本批 %d 张附件的名称", len(names))
	if exactOrder {
		timeoutMsg = fmt.Sprintf("豆包输入区未确认本批前 %d 张附件的名称和顺序", len(names))
	}
	type sliceReply struct {
		OK             bool                   `json:"ok"`
		Reason         string                 `json:"reason"`
		ToastElapsedMs int64                  `json:"toastElapsedMs"`
		RetryElapsedMs int64                  `json:"retryElapsedMs"`
		Status         doubaoAttachmentStatus `json:"status"`
	}
	runSlice := func(sliceMs int64, toastElapsedMs, retryElapsedMs int64) (sliceReply, error) {
		out, err := s.EvaluateAsync(fmt.Sprintf(`(async () => {
			%s
			const page = window.__tulaiWashPage;
			const expected = %s;
			const exactOrder = %t;
			const want = new Set(expected);
			const sliceMs = %d;
			const toastSettleMs = %d;
			const retrySettleMs = %d;
			const priorToastMs = %d;
			const priorRetryMs = %d;
			const deadline = Date.now() + sliceMs;
			let toastSince = priorToastMs > 0 ? Date.now() - priorToastMs : 0;
			let retrySince = priorRetryMs > 0 ? Date.now() - priorRetryMs : 0;
			let lastStatus = null;
			for (;;) {
				const st = page.attachmentStatus(document, window.__tulaiDoubaoUploadToastBaseline);
				const names = Array.isArray(st.names) ? st.names : [];
				const matchedCount = exactOrder
					? names.reduce((acc, name, i) => acc + (i < expected.length && name === expected[i] ? 1 : 0), 0)
					: names.reduce((acc, name) => acc + (want.has(name) ? 1 : 0), 0);
				st.matchedCount = matchedCount;
				lastStatus = st;
				const namesOK = exactOrder
					? (names.length === expected.length && expected.every((name, i) => name === names[i]))
					: (names.length === expected.length && new Set(names).size === want.size && names.every(name => want.has(name)));
				if (namesOK && st.retryCount === 0 && page.freshAttachment(document, new Set())) {
					return { ok: true, status: st };
				}
				const now = Date.now();
				if (sliceMs > 0) {
					if (st.toastCode) {
						if (!toastSince) toastSince = now;
						if (st.cardCount < expected.length || st.retryCount > 0 || (now - toastSince >= toastSettleMs)) {
							return { ok: false, reason: 'toast', toastElapsedMs: now - toastSince, retryElapsedMs: retrySince ? now - retrySince : 0, status: st };
						}
					} else {
						toastSince = 0;
					}
					if (st.retryCount > 0 && st.uploadingCount === 0) {
						if (!retrySince) retrySince = now;
						if (now - retrySince >= retrySettleMs) {
							return { ok: false, reason: 'retry', toastElapsedMs: toastSince ? now - toastSince : 0, retryElapsedMs: now - retrySince, status: st };
						}
					} else {
						retrySince = 0;
					}
				}
				if (now >= deadline) {
					return { ok: false, reason: 'pending', toastElapsedMs: toastSince ? now - toastSince : 0, retryElapsedMs: retrySince ? now - retrySince : 0, status: lastStatus };
				}
				await new Promise(resolve => setTimeout(resolve, 40));
			}
		})()`, doubaoPagePrelude(), expected, exactOrder, sliceMs, washAttachToastSettle.Milliseconds(), washAttachRetrySettle.Milliseconds(), toastElapsedMs, retryElapsedMs))
		var res sliceReply
		if err != nil {
			return res, err
		}
		if parseErr := cdp.ParseJSValue(out, &res); parseErr != nil {
			return res, parseErr
		}
		return res, nil
	}

	if !wait {
		res, err := runSlice(0, 0, 0)
		if err != nil {
			return err
		}
		if res.OK {
			return nil
		}
		logDoubaoAttachmentDiagnostic("豆包附件即时核对未通过", len(names), res.Status)
		if res.Status.RetryCount > 0 {
			return fmt.Errorf("%w: 豆包有 %d 张附件上传失败（显示重试状态）", errWashUploadRejected, res.Status.RetryCount)
		}
		return errors.New(timeoutMsg)
	}

	start := time.Now()
	var toastElapsedMs, retryElapsedMs int64
	for {
		remaining := washAttachActiveTimeout - time.Since(start)
		if remaining <= 0 {
			remaining = 0
		}
		slice := min(washAttachSliceTimeout, remaining)
		if slice <= 0 {
			slice = time.Millisecond
		}
		res, err := runSlice(slice.Milliseconds(), toastElapsedMs, retryElapsedMs)
		if err != nil {
			return err
		}
		toastElapsedMs = res.ToastElapsedMs
		retryElapsedMs = res.RetryElapsedMs
		if res.OK {
			return nil
		}
		if res.Reason == "toast" {
			logDoubaoAttachmentDiagnostic("豆包附件上传被拒", len(names), res.Status)
			return fmt.Errorf("%w: %s", errWashUploadRejected, washUploadToastReason(res.Status.ToastCode))
		}
		if res.Reason == "retry" {
			logDoubaoAttachmentDiagnostic("豆包附件显示失败重试", len(names), res.Status)
			return fmt.Errorf("%w: 豆包有 %d 张附件上传失败（显示重试状态）", errWashUploadRejected, res.Status.RetryCount)
		}
		if err := s.Ctx().Err(); err != nil {
			return err
		}
		limit := washAttachBaseTimeout
		if res.Status.CardCount > 0 && res.Status.UploadingCount > 0 {
			limit = washAttachActiveTimeout
		}
		if time.Since(start) >= limit {
			logDoubaoAttachmentDiagnostic("豆包附件确认超时", len(names), res.Status)
			if res.Status.DocCardCount > 0 && res.Status.CardCount == 0 {
				return fmt.Errorf("%w: 豆包页面已显示 %d 张附件卡但不在当前输入区范围内", errWashUploadRejected, res.Status.DocCardCount)
			}
			return errors.New(timeoutMsg)
		}
		elapsedSec := max(1, int(time.Since(start).Round(time.Second)/time.Second))
		logging.Log.Debugf("豆包附件等待中（%ds）：期望 %d 张，输入区 %d 张卡（全页 %d，匹配 %d，无名 %d，上传中 %d%s，失败 %d，busy=%t）",
			elapsedSec, len(names), res.Status.CardCount, res.Status.DocCardCount, res.Status.MatchedCount,
			res.Status.UnnamedCount, res.Status.UploadingCount, formatProgressSample(res.Status.ProgressSample),
			res.Status.RetryCount, res.Status.Busy)
	}
}

func (d Doubao) WaitForResult(s *cdp.Session, timeout time.Duration) ([]Result, error) {
	return waitForResultFor(s, "豆包", timeout, &washResultOptions{doubaoReferences: d.washNames})
}

type doubaoRouteInfo struct {
	Degraded     bool   `json:"degraded"`
	AgentPSM     string `json:"agentPsm"`
	AgentName    string `json:"agentName"`
	HasCreations bool   `json:"hasCreations"`
	HasCodeBlock bool   `json:"hasCodeBlock"`
	TextPreview  string `json:"textPreview"`
}

// inspectDoubaoRoute 拉取当前豆包对话的 SSR 页面，检查服务端是否把本轮生图请求静默改道至 flow.agent.shell。
func inspectDoubaoRoute(s *cdp.Session, names []string) *doubaoRouteInfo {
	if s == nil {
		return nil
	}
	expected, _ := json.Marshal(names)
	multi := len(names) > 1
	out, err := s.EvaluateAsync(fmt.Sprintf(`(async () => {
		const multi = %t;
		if (multi && !window.__tulaiCurrentDoubaoTurn?.()) return null;
		if (!window.TULAIDoubaoSourceMap) { %s }
		const map = window.TULAIDoubaoSourceMap;
		if (!map || typeof map.inspectRouteFromConversation !== 'function') return null;
		const names = %s;
		const here = () => location.origin + location.pathname.replace(/\/$/, '');
		const readyURL = raw => {
			try {
				const u = new URL(raw);
				if (!/^\/chat\/[^/]+$/.test(u.pathname) || /^\/chat\/local_/i.test(u.pathname)) return '';
				return u.origin + u.pathname;
			} catch (e) { return ''; }
		};
		let url = readyURL(here());
		if (!url) return null;
		let found = await map.inspectRouteFromConversation(url, names);
		const current = readyURL(here());
		if (!found && current && current !== url) {
			url = current;
			found = await map.inspectRouteFromConversation(url, names);
		}
		if (!found || readyURL(here()) !== url) return null;
		if (multi && !window.__tulaiCurrentDoubaoTurn?.()) return null;
		return found;
	})()`, multi, extbundle.DoubaoSourceMapJS(), expected))
	if err != nil {
		return nil
	}
	var info doubaoRouteInfo
	if cdp.ParseJSValue(out, &info) != nil {
		return nil
	}
	if !info.Degraded && info.AgentPSM == "" && !info.HasCreations && !info.HasCodeBlock && info.TextPreview == "" {
		return nil
	}
	return &info
}

// resolveDoubaoWash returns an index only for a unique, current-turn attachment
// URI. Keep every unassigned visible candidate for manual review.
func resolveDoubaoWash(s *cdp.Session, names []string, visible []Result) ([]Result, error) {
	expected, _ := json.Marshal(names)
	candidates, _ := json.Marshal(visible)
	out, err := s.EvaluateAsync(fmt.Sprintf(`(async () => {
		const turn = window.__tulaiDoubaoTurn;
		if (!window.__tulaiCurrentDoubaoTurn?.()) return {reason:'turn'};
		if (!window.TULAIDoubaoSourceMap) { %s }
		const map = window.TULAIDoubaoSourceMap, names = %s, images = %s;
		const diagnostic = {};
		const here = () => location.origin + location.pathname.replace(/\/$/, '');
		const submitted = turn.sentAttachments;
		const read = url => images?.length ? map.resolveFromConversation(url, names, images, diagnostic, submitted)
			: map.recoverFromConversation(url, names, submitted);
		let url = here(), found = await read(url);
		const current = here();
		if (url !== current && /^\/chat\/local_\d+$/.test(new URL(url).pathname) &&
			new URL(url).origin === location.origin && /^\/chat\/\d+$/.test(new URL(current).pathname)) {
			url = current;
			found = await read(url);
		}
		if (here() !== url || turn !== window.__tulaiDoubaoTurn || !window.__tulaiCurrentDoubaoTurn?.()) return {reason:'turn'};
		if (submitted !== turn.sentAttachments) return {reason:'unstable'};
		// 会话记录缺失时，只接受同一轮已结束的发送流与全部页面图卡一一对应。
		// 不用流式快照推断缺图，也不覆盖原对话中存在的冲突。
		if (!found && diagnostic.noHistory && submitted && turn.creations && turn.anchorConfirmed &&
			!turn.pending && images?.length === names.length) {
			found = map.resolveFromSSE({attachments:submitted, creations:turn.creations}, names, images);
		}
		return { ...found, reason:diagnostic.reason, batch:diagnostic.batch };
	})()`, extbundle.DoubaoSourceMapJS(), expected, candidates))
	var matched struct {
		Images  []Result `json:"images"`
		Indices []int    `json:"indices"`
		Review  bool     `json:"review"`
		Reason  string   `json:"reason"`
		Batch   *struct {
			Lists, Matches, Sent, Count, Named, URIs int
		} `json:"batch"`
	}
	if err := s.Ctx().Err(); err != nil {
		return nil, err
	}
	parsed := err == nil && cdp.ParseJSValue(out, &matched) == nil
	unresolved := ErrWashNeedsReview
	if parsed && matched.Reason == "pending" {
		unresolved = errWashReplyPending
	}
	if !parsed || len(matched.Images) == 0 ||
		len(matched.Images) != len(matched.Indices) || len(matched.Images) < len(visible) || len(matched.Images) > len(names) {
		if len(visible) > 0 {
			reason := washMappingReason(matched.Reason)
			if b := matched.Batch; b != nil {
				reason += fmt.Sprintf("（发送关联 %d，消息列表 %d，候选批次 %d，附件 %d，同名 %d，独立引用 %d）", b.Sent, b.Lists, b.Matches, b.Count, b.Named, b.URIs)
			}
			logging.Log.Debugf("豆包源图核对：本批 %d 张，页面 %d 张，%s", len(names), len(visible), reason)
		}
		return visible, unresolved
	}
	seen := make([]bool, len(names)+1)
	verified := 0
	for i, index := range matched.Indices {
		if index == 0 && matched.Review {
			continue
		}
		if index < 1 || index > len(names) || seen[index] {
			return visible, ErrWashNeedsReview
		}
		seen[index] = true
		matched.Images[i].SourceIndex = index
		verified++
	}
	logging.Log.Debugf("豆包源图核对：本批 %d 张，页面 %d 张，唯一关联 %d 张，待核对 %d 张", len(names), len(visible), verified, len(matched.Images)-verified)
	if unresolved == errWashReplyPending {
		return matched.Images, unresolved
	}
	if matched.Review {
		logging.Log.Debugf("豆包本批不自动补跑：%s", washMappingReason(matched.Reason))
		return matched.Images, ErrWashNeedsReview
	}
	return matched.Images, nil
}

// 仅记录预定义的原因，不输出附件名、会话内容或带签名的图片地址。
func washMappingReason(reason string) string {
	switch reason {
	case "turn":
		return "当前对话或消息轮次已改变"
	case "conversation":
		return "对话地址未就绪"
	case "unavailable":
		return "未读到对话记录"
	case "batch":
		return "无法唯一确认本批附件"
	case "submission":
		return "发送的附件名或引用与本批不一致"
	case "images":
		return "结果地址无效、重复或与原图不一致"
	case "references":
		return "源图引用缺失或有冲突"
	case "unstable":
		return "多次读取的源图关联不一致"
	case "pending":
		return errWashReplyPending.Error()
	default:
		return "未取得可验证的关联"
	}
}
