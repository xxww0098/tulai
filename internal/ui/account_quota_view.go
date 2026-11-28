package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
)

type accountQuotaView struct {
	UsageLabel         string
	UsagePct           int
	CreditsSynced      bool
	CreditsRemain      int
	CreditsTotal       int
	CreditCost         int
	CreditsResetAt     int64
	CreditsResetLabel  string
	CreditsCycle       string
	CreditsCycleLabel  string
	MemberTier         string
	MemberLabel        string
	ConcurrencyLimit   int
	ConcurrencyLabel   string
	WatermarkFree      bool
	UsagePercent       int
	PlatformLimited    bool
	LimitTips          string
	ResetCardCount     int
	CreditsSyncedAt    int64
	CreditsSyncedLabel string
}

func clampPercent(used, total int) int {
	if total <= 0 || used <= 0 {
		return 0
	}
	pct := int(math.Round(float64(used) * 100.0 / float64(total)))
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func buildAccountQuotaView(b store.Browser, dailyCap int, now time.Time) accountQuotaView {
	usedToday := b.UsedToday(now)
	view := accountQuotaView{
		CreditsRemain: -1,
		UsagePercent:  -1,
	}
	switch b.Platform {
	case provider.NameQianwen:
		return buildQwenQuotaView(b, usedToday, dailyCap, now)
	case provider.NameDoubao:
		return buildDoubaoQuotaView(b, usedToday, dailyCap, now)
	case provider.NameGemini:
		return buildGeminiQuotaView(b, usedToday, dailyCap, now)
	case provider.NameJimeng:
		return buildJimengQuotaView(b, usedToday, dailyCap, now)
	default:
		if dailyCap > 0 {
			view.UsageLabel = fmt.Sprintf("%d/%d", usedToday, dailyCap)
			view.UsagePct = clampPercent(usedToday, dailyCap)
		}
		return view
	}
}

func buildDoubaoQuotaView(b store.Browser, usedToday, dailyCap int, now time.Time) accountQuotaView {
	view := accountQuotaView{
		CreditsRemain: -1,
		UsagePercent:  -1,
	}
	if !b.QuotaSynced() {
		if dailyCap > 0 {
			view.UsageLabel = fmt.Sprintf("%d/%d", usedToday, dailyCap)
			view.UsagePct = clampPercent(usedToday, dailyCap)
		}
		return view
	}

	view.CreditsSynced = true
	view.MemberTier = b.MemberTier
	view.MemberLabel = strings.TrimSpace(b.MemberName)
	if view.MemberLabel == "" {
		if b.MemberTier == "vip" {
			view.MemberLabel = "豆包订阅"
		} else {
			view.MemberLabel = "免费体验"
		}
	}
	view.UsagePercent = b.UsagePercent
	view.PlatformLimited = b.PlatformLimited
	view.LimitTips = strings.TrimSpace(b.LimitTips)
	view.ResetCardCount = max(b.ResetCardCount, 0)
	effectiveResetAt := effectiveQuotaResetAt(b.CreditsResetAt, b.CreditsSyncedAt)
	view.CreditsResetAt = effectiveResetAt
	view.CreditsCycle = b.CreditsCycle
	view.CreditsCycleLabel = formatCreditsCycleLabel(b.CreditsCycle)
	view.CreditsSyncedAt = b.CreditsSyncedAt
	view.CreditsSyncedLabel = formatSyncedAtLabel(b.CreditsSyncedAt, now)

	// 付费订阅（有具体剩余额度）
	if b.MemberTier == "vip" || b.CreditsRemain >= 0 {
		view.CreditsRemain = b.CreditsRemain
		view.CreditsTotal = b.CreditsTotal
		view.CreditsResetLabel = formatCreditsResetLabel(effectiveResetAt, b.CreditsCycle, now)
		if view.CreditsRemain >= 0 && view.CreditsTotal > 0 {
			usedCredits := max(0, view.CreditsTotal-view.CreditsRemain)
			view.UsagePct = clampPercent(usedCredits, view.CreditsTotal)
			if view.CreditsRemain == 0 {
				view.UsageLabel = fmt.Sprintf("0/%d 额度 · 已耗尽", view.CreditsTotal)
			} else {
				view.UsageLabel = fmt.Sprintf("余 %d/%d 额度", view.CreditsRemain, view.CreditsTotal)
			}
		} else if view.CreditsRemain >= 0 {
			if view.CreditsRemain == 0 {
				view.UsageLabel = "0 额度 · 已耗尽"
				view.UsagePct = 100
			} else {
				view.UsageLabel = fmt.Sprintf("余 %d 额度", view.CreditsRemain)
			}
		}
		if view.PlatformLimited {
			view.UsagePct = 100
		} else if view.UsagePercent >= 0 && view.UsagePercent > view.UsagePct {
			view.UsagePct = view.UsagePercent
		}
		return view
	}

	// 豆包免费版（动态限额池，无固定剩余张数，但有窗口已用百分比、限流状态与重置卡）
	if view.PlatformLimited {
		view.UsagePct = 100
		view.UsageLabel = "已触发限额"
		if view.CreditsResetAt > now.Unix() {
			view.CreditsResetLabel = formatDoubaoResumeLabel(view.CreditsResetAt, now)
		}
		return view
	}
	if view.CreditsResetAt > now.Unix() {
		view.CreditsResetLabel = formatCreditsResetLabel(view.CreditsResetAt, view.CreditsCycle, now)
	}
	if view.UsagePercent > 0 {
		view.UsagePct = view.UsagePercent
		view.UsageLabel = fmt.Sprintf("窗口已用 %d%%", view.UsagePercent)
	} else if dailyCap > 0 {
		view.UsagePct = clampPercent(usedToday, dailyCap)
		view.UsageLabel = fmt.Sprintf("额度正常 · 今日 %d/%d", usedToday, dailyCap)
	} else {
		view.UsageLabel = "额度正常"
	}
	return view
}

func buildGeminiQuotaView(b store.Browser, usedToday, dailyCap int, now time.Time) accountQuotaView {
	view := accountQuotaView{
		CreditsRemain: -1,
		UsagePercent:  -1,
	}
	if !b.QuotaSynced() {
		if dailyCap > 0 {
			view.UsageLabel = fmt.Sprintf("今日 %d/%d · 待同步额度", usedToday, dailyCap)
			view.UsagePct = clampPercent(usedToday, dailyCap)
		} else {
			view.UsageLabel = fmt.Sprintf("今日 %d 次 · 待同步额度", usedToday)
		}
		return view
	}

	view.CreditsSynced = true
	view.CreditsRemain = b.CreditsRemain
	view.CreditsTotal = b.CreditsTotal
	view.CreditCost = b.CreditCost
	effectiveResetAt := effectiveQuotaResetAt(b.CreditsResetAt, b.CreditsSyncedAt)
	view.CreditsResetAt = effectiveResetAt
	view.CreditsCycle = b.CreditsCycle
	view.CreditsCycleLabel = formatCreditsCycleLabel(b.CreditsCycle)
	view.CreditsResetLabel = formatCreditsResetLabel(effectiveResetAt, b.CreditsCycle, now)
	view.MemberTier = b.MemberTier
	view.MemberLabel = strings.TrimSpace(b.MemberName)
	if view.MemberLabel == "" {
		switch strings.ToLower(strings.TrimSpace(b.MemberTier)) {
		case "ultra":
			view.MemberLabel = "AI Ultra"
		case "pro":
			view.MemberLabel = "AI Pro"
		case "plus":
			view.MemberLabel = "AI Plus"
		default:
			view.MemberLabel = "免费版"
		}
	}
	view.CreditsSyncedAt = b.CreditsSyncedAt
	view.CreditsSyncedLabel = formatSyncedAtLabel(b.CreditsSyncedAt, now)

	switch {
	case (b.CreditsCycle == cdp.GeminiQuotaCycleFiveHour || b.CreditsCycle == cdp.GeminiQuotaCycleWeekly) && b.CreditsRemain >= 0:
		usedPct := 100 - b.CreditsRemain
		if usedPct < 0 {
			usedPct = 0
		}
		if usedPct > 100 {
			usedPct = 100
		}
		view.UsagePct = usedPct
		if b.CreditsRemain == 0 {
			view.UsageLabel = "剩余 0% · 已耗尽"
		} else {
			view.UsageLabel = fmt.Sprintf("余 %d%%", b.CreditsRemain)
		}
	case b.CreditsCycle == cdp.GeminiQuotaCycleAICredits && b.CreditsRemain >= 0:
		if b.CreditsRemain == 0 {
			view.UsagePct = 100
			view.UsageLabel = "0 AI积分 · 已耗尽"
		} else {
			view.UsageLabel = fmt.Sprintf("余 %d AI积分", b.CreditsRemain)
		}
	case b.CreditsRemain >= 0 && b.CreditsTotal > 0:
		used := max(0, b.CreditsTotal-b.CreditsRemain)
		view.UsagePct = clampPercent(used, b.CreditsTotal)
		if b.CreditsRemain == 0 {
			view.UsageLabel = fmt.Sprintf("0/%d · 已耗尽", b.CreditsTotal)
		} else {
			view.UsageLabel = fmt.Sprintf("余 %d/%d", b.CreditsRemain, b.CreditsTotal)
		}
	case dailyCap > 0:
		view.UsageLabel = fmt.Sprintf("今日 %d/%d", usedToday, dailyCap)
		view.UsagePct = clampPercent(usedToday, dailyCap)
	default:
		view.UsageLabel = view.MemberLabel
	}
	return view
}

func formatDoubaoResumeLabel(resetAt int64, now time.Time) string {
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	t := time.Unix(resetAt, 0).In(loc)
	ny, nm, nd := now.In(loc).Date()
	ty, tm, td := t.Date()
	if ny == ty && nm == tm && nd == td {
		return fmt.Sprintf("预计 %s 恢复", t.Format("15:04"))
	}
	return fmt.Sprintf("预计 %s 恢复", t.Format("01-02 15:04"))
}

func populateSyncedCreditHeader(view *accountQuotaView, b store.Browser, vipFallback, freeFallback string, now time.Time) {
	view.CreditsSynced = true
	view.CreditsRemain = b.CreditsRemain
	view.CreditsTotal = b.CreditsTotal
	effectiveResetAt := effectiveQuotaResetAt(b.CreditsResetAt, b.CreditsSyncedAt)
	view.CreditsResetAt = effectiveResetAt
	view.CreditsCycle = b.CreditsCycle
	view.CreditsCycleLabel = formatCreditsCycleLabel(b.CreditsCycle)
	view.CreditsResetLabel = formatCreditsResetLabel(effectiveResetAt, b.CreditsCycle, now)
	view.MemberTier = b.MemberTier
	view.MemberLabel = strings.TrimSpace(b.MemberName)
	if view.MemberLabel == "" {
		if b.MemberTier == "vip" {
			view.MemberLabel = vipFallback
		} else {
			view.MemberLabel = freeFallback
		}
	}
	view.WatermarkFree = b.WatermarkFree
	view.CreditsSyncedAt = b.CreditsSyncedAt
	view.CreditsSyncedLabel = formatSyncedAtLabel(b.CreditsSyncedAt, now)
}

func populateCreditsQuotaSummary(view *accountQuotaView, usedToday, dailyCap int, fallbackMemberLabel bool) {
	switch {
	case view.CreditsRemain >= 0 && view.CreditsTotal > 0:
		usedCredits := max(0, view.CreditsTotal-view.CreditsRemain)
		view.UsagePct = clampPercent(usedCredits, view.CreditsTotal)
		if view.CreditsRemain == 0 {
			view.UsageLabel = fmt.Sprintf("0/%d 积分 · 已耗尽", view.CreditsTotal)
		} else if view.CreditCost > 1 && view.CreditsRemain < view.CreditCost {
			view.UsageLabel = fmt.Sprintf("余 %d/%d 积分 · 不足1张", view.CreditsRemain, view.CreditsTotal)
			view.UsagePct = 100
		} else {
			view.UsageLabel = fmt.Sprintf("余 %d/%d 积分", view.CreditsRemain, view.CreditsTotal)
		}
	case view.CreditsRemain >= 0:
		if view.CreditsRemain == 0 {
			view.UsageLabel = "0 积分 · 已耗尽"
			view.UsagePct = 100
		} else if view.CreditCost > 1 && view.CreditsRemain < view.CreditCost {
			view.UsageLabel = fmt.Sprintf("余 %d 积分 · 不足1张", view.CreditsRemain)
			view.UsagePct = 100
		} else {
			view.UsageLabel = fmt.Sprintf("余 %d 积分", view.CreditsRemain)
		}
	case dailyCap > 0:
		view.UsageLabel = fmt.Sprintf("今日 %d/%d", usedToday, dailyCap)
		view.UsagePct = clampPercent(usedToday, dailyCap)
	case fallbackMemberLabel:
		view.UsageLabel = view.MemberLabel
	}
}

func buildQwenQuotaView(b store.Browser, usedToday, dailyCap int, now time.Time) accountQuotaView {
	view := accountQuotaView{
		CreditsRemain: -1,
		UsagePercent:  -1,
		CreditCost:    b.CreditCost,
	}
	if view.CreditCost <= 0 {
		view.CreditCost = cdp.QwenDefaultCreditCost
	}

	if !b.QuotaSynced() {
		view.ConcurrencyLabel = "免费突发≤6(建议2) · 会员不限"
		if dailyCap > 0 {
			view.UsageLabel = fmt.Sprintf("今日 %d/%d · 待同步积分", usedToday, dailyCap)
			view.UsagePct = clampPercent(usedToday, dailyCap)
		} else {
			view.UsageLabel = fmt.Sprintf("今日 %d 次 · 待同步积分", usedToday)
		}
		return view
	}

	populateSyncedCreditHeader(&view, b, "创作会员", "免费套餐", now)
	view.ConcurrencyLimit = b.AccountConcurrency
	view.ConcurrencyLabel = formatQwenConcurrencyLabel(b.AccountConcurrency, b.MemberTier)
	populateCreditsQuotaSummary(&view, usedToday, dailyCap, false)
	return view
}

func buildJimengQuotaView(b store.Browser, usedToday, dailyCap int, now time.Time) accountQuotaView {
	view := accountQuotaView{
		CreditsRemain: -1,
		UsagePercent:  -1,
		CreditCost:    b.CreditCost,
	}
	if view.CreditCost <= 0 {
		view.CreditCost = cdp.JimengDefaultCreditCost
	}
	if !b.QuotaSynced() {
		if dailyCap > 0 {
			view.UsageLabel = fmt.Sprintf("今日 %d/%d · 待同步积分", usedToday, dailyCap)
			view.UsagePct = clampPercent(usedToday, dailyCap)
		} else {
			view.UsageLabel = fmt.Sprintf("今日 %d 次 · 待同步积分", usedToday)
		}
		return view
	}

	populateSyncedCreditHeader(&view, b, "即梦会员", "免费版", now)
	populateCreditsQuotaSummary(&view, usedToday, dailyCap, true)
	return view
}

func formatCreditsCycleLabel(cycle string) string {
	switch strings.TrimSpace(cycle) {
	case "daily":
		return "每日刷新"
	case "7d":
		return "7日周期"
	case "monthly":
		return "会员月度"
	case "yearly":
		return "会员年度"
	case cdp.GeminiQuotaCycleFiveHour:
		return "5小时窗口"
	case cdp.GeminiQuotaCycleWeekly:
		return "每周上限"
	case cdp.GeminiQuotaCycleAICredits:
		return "AI 积分"
	case cdp.GeminiQuotaCycleWindow:
		return "周期窗口"
	default:
		return ""
	}
}

// effectiveQuotaResetAt 过滤掉在最近一次同步时就已经过期的历史刷新时间，
// 避免刚同步完成后界面仍提示「已到期 · 待同步刷新」。
func effectiveQuotaResetAt(resetAt, syncedAt int64) int64 {
	if resetAt > 0 && syncedAt >= resetAt {
		return 0
	}
	return resetAt
}

func formatCreditsResetLabel(resetAt int64, cycle string, now time.Time) string {
	trimmedCycle := strings.TrimSpace(cycle)
	if resetAt <= 0 {
		switch trimmedCycle {
		case "daily":
			return "每日 00:00 刷新"
		case "7d":
			return "7日周期到期"
		case "monthly":
			return "按月刷新"
		case "yearly":
			return "按年刷新"
		case cdp.GeminiQuotaCycleFiveHour:
			return "5小时滚动刷新"
		case cdp.GeminiQuotaCycleWeekly:
			return "每周滚动刷新"
		default:
			return ""
		}
	}
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	t := time.Unix(resetAt, 0).In(loc)
	if !now.Before(t) {
		return "已到期 · 待同步刷新"
	}
	suffix := "到期"
	if trimmedCycle == cdp.GeminiQuotaCycleFiveHour || trimmedCycle == cdp.GeminiQuotaCycleWeekly {
		suffix = "刷新"
	}
	ny, nm, nd := now.In(loc).Date()
	ty, tm, td := t.Date()
	if ny == ty && nm == tm && nd == td {
		if t.Hour() == 23 && t.Minute() >= 59 {
			return "今日 23:59 刷新"
		}
		return fmt.Sprintf("今日 %s %s", t.Format("15:04"), suffix)
	}
	tomorrow := now.In(loc).AddDate(0, 0, 1)
	if tomorrow.Year() == ty && tomorrow.Month() == tm && tomorrow.Day() == td {
		return fmt.Sprintf("明日 %s %s", t.Format("15:04"), suffix)
	}
	return fmt.Sprintf("%s %s", t.Format("01-02 15:04"), suffix)
}

func formatQwenConcurrencyLabel(limit int, memberTier string) string {
	if limit < 0 || strings.EqualFold(strings.TrimSpace(memberTier), "vip") {
		return "不限并发"
	}
	if limit > 0 {
		return fmt.Sprintf("单号≤%d(建议2)", limit)
	}
	return "单号≤6(建议2)"
}

func formatSyncedAtLabel(syncedAt int64, now time.Time) string {
	if syncedAt <= 0 {
		return ""
	}
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	t := time.Unix(syncedAt, 0).In(loc)
	diff := now.Sub(t)
	if diff >= 0 && diff < time.Minute {
		return "刚刚同步"
	}
	ny, nm, nd := now.In(loc).Date()
	ty, tm, td := t.Date()
	if ny == ty && nm == tm && nd == td {
		return fmt.Sprintf("%s 同步", t.Format("15:04"))
	}
	return fmt.Sprintf("%s 同步", t.Format("01-02 15:04"))
}
