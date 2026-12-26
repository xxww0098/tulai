package tasks

import (
	"errors"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/strategy"
)

// DefaultDailyCap 是每个账号每天最多出图的次数。到了就换号，不需要先打开设置。
const DefaultDailyCap = 100

const mildPhrase = "画面温和、健康，适合公开展示"

// FailClass 是失败卡片上的一类原因。额度用完和限流共用一个按钮。
type FailClass int

const (
	FailUnknown FailClass = iota
	FailModeration
	FailAuth
	FailQuota
	FailCaptcha
	FailNetwork
	FailUpload
	FailUnmatched
	FailReview
)

// FailHint 是卡片上的一句话和一个按钮。
type FailHint struct {
	Class    FailClass
	Sentence string
	Button   string
}

// DefaultRiskyWords 是审核失败时从提示词里去掉的一小列词。设置里可以改。
func DefaultRiskyWords() []string {
	return []string{"血腥", "暴力", "裸体", "色情", "性感", "裸露", "枪支", "武器", "自杀", "毒品"}
}

// RiskySetting 是写进配置库的默认词表。
func RiskySetting() string {
	return strings.Join(DefaultRiskyWords(), ",")
}

// ParseWords 把逗号或换行分隔的词表拆开。
func ParseWords(raw string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n'
	}) {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// UnmatchedResultDirectory reads the saved output location from an existing task record.
func UnmatchedResultDirectory(message string) (string, bool) {
	_, path, ok := strings.Cut(message, "未匹配结果保存在 ")
	if !ok {
		_, path, ok = strings.Cut(message, "待核对结果保存在 ")
	}
	path, _, _ = strings.Cut(path, "\n")
	return strings.TrimSpace(path), ok
}

// FailureHint also considers whether the stored row had a confirmed terminal state.
func (t Task) FailureHint() FailHint {
	if t.Status == StatusNeedsReview && t.InterruptedFrom != nil {
		return ClassifyFailure(StatusNeedsReview, "")
	}
	return ClassifyFailure(t.Status, t.Error)
}

func (t Task) RequiresIndividualReview() bool {
	if t.Status != StatusFailed && t.Status != StatusNeedsReview {
		return false
	}
	class := t.FailureHint().Class
	return class == FailReview || class == FailUnmatched
}

func (t Task) CanRetryInBatch() bool {
	switch t.Status {
	case StatusNeedsUser:
		return true
	case StatusSkipped:
		return t.Worked()
	case StatusFailed, StatusNeedsReview:
		return !t.RequiresIndividualReview()
	}
	return false
}

func sendUnconfirmed(text string) bool {
	return strings.Contains(text, "发送状态未确认") || strings.Contains(text, "E_SEND_UNCERTAIN")
}

// ClassifyFailure 给一条失败任务一句话和一个按钮。
// 额度、限流、验证码、登录沿用 classifyFault，不另写一套探测。
// 超时、额度不足、需登录、已停止要写出类别，不能收成一句「出图失败」。
func ClassifyFailure(status Status, raw string) FailHint {
	if status == StatusNeedsReview {
		if strings.HasPrefix(raw, "裂变相似度") {
			return FailHint{FailUnknown, raw, "重新生成"}
		}
		return FailHint{FailReview, "上次任务已中断，请先核对原账号网页和已保存图片", "核对后重新生成"}
	}
	if status == StatusNeedsUser {
		return FailHint{FailCaptcha, "需要在网页里完成验证", "重试"}
	}
	text := strings.TrimSpace(raw)
	if status == StatusSkipped {
		return FailHint{FailUnknown, "已停止", "重试"}
	}
	if _, ok := UnmatchedResultDirectory(raw); ok {
		if strings.Contains(raw, errWashFrame.Error()) || strings.Contains(raw, "洗图回图含四边展示框") {
			return FailHint{FailUnmatched, "回图含展示框或成对白边，已放入待核对", "查看待核对"}
		}
		return FailHint{FailUnmatched, "结果已放入待核对，请检查", "查看待核对"}
	}
	if sendUnconfirmed(text) {
		return FailHint{FailReview, "发送状态未确认，请先检查原账号网页", "核对后重试"}
	}
	if strings.Contains(text, "已确认接收本批") {
		return FailHint{FailReview, text, "核对后重试"}
	}
	if strings.Contains(text, "未按源图保存") {
		return FailHint{FailUnknown, "无法确认图片对应关系，请检查豆包页面", "重试"}
	}
	if strings.Contains(text, "已按源图关联保存") {
		return FailHint{FailUnknown, "豆包本批少返回了这张图的结果，其余已保存", "重试"}
	}
	if strings.Contains(text, "已停止") {
		return FailHint{FailUnknown, "已停止", "重试"}
	}
	if strings.Contains(text, "出图超时") {
		if msg, ok := strings.CutPrefix(text, "出图超时："); ok && strings.Contains(msg, "已发送") {
			return FailHint{FailReview, msg, "核对后重试"}
		}
		return FailHint{FailUnknown, "出图超时，请重试", "重试"}
	}
	if strings.Contains(text, "需登录") {
		return FailHint{FailAuth, "需登录，请重试", "去重登"}
	}
	if strings.Contains(text, cdp.ErrDoubaoWorkMode.Error()) {
		return FailHint{FailUnknown, cdp.ErrDoubaoWorkMode.Error(), "重试"}
	}
	if text == "" {
		return FailHint{FailUnknown, "出图失败，请重试", "重试"}
	}
	if isModeration(errors.New(text)) {
		if strings.Contains(text, "版权") {
			return FailHint{FailModeration, "触发版权限制，无法生成", "改提示词重试"}
		}
		return FailHint{FailModeration, "这条内容没通过审核", "改提示词重试"}
	}
	switch classifyFault(errors.New(text)) {
	case faultDegraded:
		return FailHint{FailQuota, "当前账号已被平台限制生图（仅出文字），请换账号重试", "换账号重试"}
	case faultQuota:
		sentence := "账号额度已用完"
		if strings.Contains(text, "额度不足") {
			sentence = "额度不足，请重试"
		}
		return FailHint{FailQuota, sentence, "换账号重试"}
	case faultRate:
		return FailHint{FailQuota, "请求太频繁，请稍后再试", "换账号重试"}
	case faultAuth:
		return FailHint{FailAuth, "登录失效了，请重新登录", "去重登"}
	case faultCaptcha:
		return FailHint{FailCaptcha, "需要在网页里完成验证", "重试"}
	}
	if isCaptchaText(text) {
		return FailHint{FailCaptcha, "需要在网页里完成验证", "重试"}
	}
	if strings.Contains(text, "会员专属") || strings.Contains(text, "开通创作会员") {
		return FailHint{FailQuota, "当前账号触发会员专属限制，请换账号重试", "换账号重试"}
	}
	if strings.Contains(text, "输出比例") {
		return FailHint{FailUnknown, "网页端输出比例设置失败，请重试", "重试"}
	}
	if isUploadText(text) {
		return FailHint{FailUpload, "图片上传失败", "换图"}
	}
	if isNetworkText(text) {
		return FailHint{FailNetwork, "网络中断了，请重试", "重试"}
	}
	return FailHint{FailUnknown, "出图失败，请重试", "重试"}
}

func isModeration(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, strategy.ErrModeration) {
		return true
	}
	text := err.Error()
	return strings.Contains(text, "审核不通过") || strings.Contains(text, "E_MODERATION")
}

func isCaptchaText(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(text, "验证") || strings.Contains(text, "滑块") || strings.Contains(text, "E_CAPTCHA") || strings.Contains(lower, "captcha")
}

func isUploadText(text string) bool {
	return strings.Contains(text, "E_UPLOAD_FAIL") || strings.Contains(text, "上传失败") || strings.Contains(text, "上传:") || strings.Contains(text, "上传：")
}

func isNetworkText(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(text, "网络") || strings.Contains(text, "未连接") || strings.Contains(text, "E_NOT_CONNECTED") ||
		strings.Contains(lower, "websocket") || strings.Contains(lower, "connection") || strings.Contains(lower, "target closed")
}

// SoftenPrompt 去掉风险词，并补上一句温和说法。已经改过的句子不会叠第二遍。
func SoftenPrompt(prompt string, words []string) string {
	if len(words) == 0 {
		words = DefaultRiskyWords()
	}
	out := prompt
	for _, word := range words {
		word = strings.TrimSpace(word)
		if word == "" {
			continue
		}
		out = strings.ReplaceAll(out, word, "")
	}
	out = strings.Join(strings.Fields(out), " ")
	if strings.Contains(out, mildPhrase) {
		return out
	}
	out = strings.Trim(out, "，,。 ")
	if out == "" {
		out = "一张温和的插画"
	}
	return out + "。" + mildPhrase
}

func (e *Engine) caps() CapFor {
	if e == nil {
		return FlatCap(DefaultDailyCap)
	}
	return CapsFrom(e.opts.DailyCaps, e.opts.DailyCap)
}

// capFor 是这个供应商每个账号的每日上限。
func (e *Engine) capFor(platform string) int {
	return e.caps().For(platform)
}

func (e *Engine) softenModeration(t *Task, err error) (again, stop bool) {
	if t == nil || !isModeration(err) {
		return false, false
	}
	if t.soften >= 2 {
		t.Error = err.Error()
		t.Status = StatusFailed
		return false, true
	}
	t.Prompt = SoftenPrompt(t.Prompt, e.opts.RiskyWords)
	t.Rewritten = true
	t.soften++
	t.submitted = false
	t.sendSeq++
	t.sentURL, t.sentWrap = "", ""
	t.Error = ""
	if t.Attempts > 0 {
		t.Attempts--
	}
	return true, false
}

// noteUse 在这一单结束时记下次数。派出时先不记，避免正在跑的账号被当成已经用满，把并发名额收掉。
func (e *Engine) noteUse(t Task, previousSoften int) {
	e.noteUseMembers([]Task{t}, previousSoften)
}

// noteUseMembers 将同账号的一批成员汇总为单次 SQLite 写入，避免 10 图洗图产生 10 次串行事务。
func (e *Engine) noteUseMembers(members []Task, previousSoften int) {
	if e == nil || e.store == nil || len(members) == 0 {
		return
	}
	type tally struct {
		used, success, failed int
	}
	var order []int64
	byID := make(map[int64]*tally, 1)
	for _, t := range members {
		if t.Attempts == 0 || (t.rotated && t.Status == StatusPending) {
			continue
		}
		id := t.ranOn
		if id == 0 {
			id = t.slot
		}
		if id <= 0 {
			continue
		}
		entry := byID[id]
		if entry == nil {
			entry = &tally{}
			byID[id] = entry
			order = append(order, id)
		}
		switch t.Status {
		case StatusSuccess:
			entry.success++
		case StatusFailed:
			entry.failed++
		}
		if !t.noUse {
			entry.used += 1 + t.soften - previousSoften
		}
	}
	if len(order) == 0 {
		return
	}
	now := time.Now()
	for _, id := range order {
		entry := byID[id]
		if err := e.store.RecordUse(id, now, entry.used, entry.success, entry.failed); err != nil {
			logging.Log.Errorf("保存账号今日统计失败: %v", err)
		}
	}
}

// JitterWait 把发送间隔散开到 [base/2, base*3/2]。base 为 0 时不等。
// unit 取 [0,1]。
func JitterWait(base time.Duration, unit float64) time.Duration {
	if base <= 0 {
		return 0
	}
	if unit < 0 {
		unit = 0
	}
	if unit > 1 {
		unit = 1
	}
	span := float64(base) / 2
	wait := time.Duration(float64(base) + (unit*2-1)*span)
	if wait < 0 {
		return 0
	}
	return wait
}
