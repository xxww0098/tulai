package strategy

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xxww0098/tulai/extension"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/provider"
)

// Doubao 豆包策略。
type Doubao struct {
	base
	washNames []string // 多图洗图当前消息内的唯一上传文件名，按源图顺序排列。
	washDir   string
}

// Platform 平台名。
func (Doubao) Platform() string { return provider.NameDoubao }

// HomeURL 豆包图像生成入口。
func (Doubao) HomeURL() string { return provider.MustByID(provider.Doubao).HomeURL }

func doubaoPagePrelude() string {
	pageJS := extbundle.DoubaoPageJS()
	rev := fmt.Sprintf("%x", sha256.Sum256([]byte(pageJS)))
	return `if (!window.__tulaiWashPage || window.__tulaiWashPageRev !== ` + fmt.Sprintf("%q", rev) + `) {` + pageJS + `
			window.__tulaiWashPage = window.TULAIPage;
			window.__tulaiWashPageRev = ` + fmt.Sprintf("%q", rev) + `;
		}`
}

// ensureDoubaoImageMode 确认输入区处于「图像生成」模式；已选中时不点击。
func ensureDoubaoImageMode(s *cdp.Session) error {
	if s == nil {
		return nil
	}
	s.EnsureBase()
	out, err := s.EvaluateAsync(`(async () => {
		` + doubaoPagePrelude() + `
		return JSON.stringify(await window.__tulaiWashPage.ensureImageMode(document));
	})()`)
	if err != nil {
		return err
	}
	var mode struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := cdp.ParseJSValue(out, &mode); err != nil {
		return err
	}
	if !mode.OK {
		return fmt.Errorf("进入豆包图像生成模式: %s", mode.Error)
	}
	return nil
}

// EnsureImageMode 确认豆包处于「图像生成」模式；已选中时零点击直接返回。
func (Doubao) EnsureImageMode(s *cdp.Session) error {
	return ensureDoubaoImageMode(s)
}

// CleanComposer 在新对话或复用对话中先进入图像模式，之后才上传或填词。
func (d Doubao) CleanComposer(s *cdp.Session) error {
	return d.base.cleanComposerWithMode(s, ensureDoubaoImageMode)
}

// SetOutputRatio 在豆包图像模式下调用原生「比例」菜单。返回是否生效与失败原因。
func (Doubao) SetOutputRatio(s *cdp.Session, ratio string) (bool, string) {
	if s == nil || strings.TrimSpace(ratio) == "" {
		return false, ""
	}
	arg, err := json.Marshal(strings.TrimSpace(ratio))
	if err != nil {
		return false, err.Error()
	}
	s.EnsureBase()
	for attempt := 0; attempt < 2; attempt++ {
		out, err := s.EvaluateAsync(`(async () => {
			` + doubaoPagePrelude() + `
			if (!window.__tulaiWashPage || typeof window.__tulaiWashPage.setOutputRatio !== 'function') {
				return JSON.stringify({ ok: false, error: '页面脚本不支持原生比例' });
			}
			return JSON.stringify(await window.__tulaiWashPage.setOutputRatio(document, ` + string(arg) + `));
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
		if err := ensureDoubaoImageMode(s); err != nil {
			return false, err.Error()
		}
	}
	return false, "未找到「比例」入口"
}

// doubaoImageModeActive 快速同步检查豆包当前是否仍处于「图像生成」模式（用于写入提示词后发送前的最终防线）。
func doubaoImageModeActive(s *cdp.Session) (bool, error) {
	if s == nil {
		return true, nil
	}
	out, err := s.Evaluate(`(() => {
		` + doubaoPagePrelude() + `
		return !!(window.__tulaiWashPage && window.__tulaiWashPage.imageModeActive && window.__tulaiWashPage.imageModeActive(document));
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

// SendPrompt 发送前再确认图像模式：文生图只靠清理时切一次不够，
// 图生图上传源图后输入区可能被页面重绘掉已选技能，两种任务都以
// 发送瞬间处于图像生成模式为准，未选中就先补点再写词发送。
func (d Doubao) SendPrompt(s *cdp.Session, prompt string) error {
	if err := ensureDoubaoImageMode(s); err != nil {
		return err
	}
	if len(d.washNames) > 1 {
		prompt = DoubaoWashPrompt(prompt, d.washNames)
		if err := checkWashAttachmentsSet(s, d.washNames, false); err != nil {
			return err
		}
		if err := MarkDoubaoTurn(s, prompt); err != nil {
			return err
		}
	}
	return d.base.sendPromptWithPostInsertGuard(s, prompt, ensureDoubaoImageMode, doubaoImageModeActive)
}

// FetchResultBytes 豆包覆盖：先要原图地址，再按页面 referer 和浏览器登录态去拉。
func (d Doubao) FetchResultBytes(s *cdp.Session, raw string) ([]byte, error) {
	return d.base.fetchResultCandidates(s, OriginalImageURL(raw), PreferUnwatermarkedURL(raw), raw)
}

// FetchRawResultBytes 保留接口返回的原图签名，不改写 CDN 模板。
func (d Doubao) FetchRawResultBytes(s *cdp.Session, raw string) ([]byte, error) {
	return d.base.FetchResultBytes(s, raw)
}

// OriginalImageURL 去掉 imagex 的 ~tplv 缩略图模板，留下对象原图地址。
// 没有模板时原样返回。签名跟模板绑在一起时，调用方还会再试页面上的原地址。
func OriginalImageURL(raw string) string {
	clean := PreferUnwatermarkedURL(raw)
	i := strings.Index(clean, "~tplv-")
	if i <= 0 {
		return clean
	}
	tail := ""
	if q := strings.IndexAny(clean[i:], "?#"); q >= 0 {
		tail = clean[i+q:]
	}
	return clean[:i] + tail
}

// PreferUnwatermarkedURL 去掉豆包 CDN 用来带水印的查询。
// 查询里出现 watermark 或 wm=（忽略大小写）时丢掉整段查询，没有这些参数时原样返回。
// 千问结果地址不用这组参数，因此不会被改写；这里不识别别的站点参数。
func PreferUnwatermarkedURL(raw string) string {
	if i := strings.Index(raw, "?"); i > 0 {
		lower := strings.ToLower(raw[i:])
		if strings.Contains(lower, "watermark") || strings.Contains(lower, "wm=") {
			return raw[:i]
		}
	}
	return raw
}
