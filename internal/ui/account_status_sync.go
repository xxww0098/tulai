package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
)

func probeWithOverride[T any](
	a *App,
	ctx context.Context,
	endpoint string,
	override func() func(context.Context, string) (T, error),
	fallback func(context.Context, string) (T, error),
) (T, error) {
	a.mu.Lock()
	fn := override()
	a.mu.Unlock()
	if fn != nil {
		return fn(ctx, endpoint)
	}
	return fallback(ctx, endpoint)
}

func (a *App) probeQwenStatus(ctx context.Context, endpoint string) (cdp.QwenStatus, error) {
	return probeWithOverride(a, ctx, endpoint, func() func(context.Context, string) (cdp.QwenStatus, error) { return a.qwenStatusProbe }, cdp.ProbeQwenStatus)
}

func (a *App) probeDoubaoStatus(ctx context.Context, endpoint string) (cdp.DoubaoStatus, error) {
	return probeWithOverride(a, ctx, endpoint, func() func(context.Context, string) (cdp.DoubaoStatus, error) { return a.doubaoStatusProbe }, cdp.ProbeDoubaoStatus)
}

func (a *App) probeGeminiStatus(ctx context.Context, endpoint string) (cdp.GeminiStatus, error) {
	return probeWithOverride(a, ctx, endpoint, func() func(context.Context, string) (cdp.GeminiStatus, error) { return a.geminiStatusProbe }, cdp.ProbeGeminiStatus)
}

func (a *App) probeJimengStatus(ctx context.Context, endpoint string) (cdp.JimengStatus, error) {
	return probeWithOverride(a, ctx, endpoint, func() func(context.Context, string) (cdp.JimengStatus, error) { return a.jimengStatusProbe }, cdp.ProbeJimengStatus)
}

func (a *App) ensureJimengWatermark(ctx context.Context, endpoint string) (cdp.JimengWatermarkResult, error) {
	return probeWithOverride(a, ctx, endpoint, func() func(context.Context, string) (cdp.JimengWatermarkResult, error) {
		return a.jimengWatermarkEnsure
	}, cdp.EnsureJimengWatermarkSetting)
}

func (a *App) ensureJimengWatermarkOnLogin(accountName, endpoint string) {
	if a == nil || endpoint == "" {
		return
	}
	a.mu.Lock()
	skipRealProbe := a.wizardProbe != nil && a.jimengWatermarkEnsure == nil
	a.mu.Unlock()
	if skipRealProbe {
		return
	}
	displayName := strings.TrimSpace(accountName)
	if displayName == "" {
		displayName = "即梦"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	res, err := a.ensureJimengWatermark(ctx, endpoint)
	cancel()
	if err != nil {
		logging.Log.Debugf("自动开启即梦账号「%s」官方去水印设置失败（将使用本地去水印兜底）: %v", displayName, err)
		return
	}
	if res.Updated {
		logging.Log.Info("已自动为即梦账号「%s」开启官方去除「AI生成」水印设置", displayName)
		return
	}
	if !res.OK && !res.Skipped && res.Error != "" {
		logging.Log.Debugf("自动开启即梦账号「%s」官方去水印设置未生效（%s，将使用本地去水印兜底）", displayName, res.Error)
	}
}

func (a *App) probeJimengTargetModelCost(ctx context.Context, endpoint string) (int, error) {
	a.mu.Lock()
	hasCustomProbe := a.jimengStatusProbe != nil
	a.mu.Unlock()
	if hasCustomProbe {
		return 0, nil
	}
	return cdp.ProbeJimengTargetModelCost(ctx, endpoint)
}

func applyNormalizedAccountQuota[T any](
	a *App,
	id int64,
	platformLabel string,
	raw T,
	normalize func(T, time.Time) (store.AccountQuota, bool),
	autoName func(T) string,
) (store.AccountQuota, bool) {
	if a == nil || id <= 0 || a.store == nil {
		return store.AccountQuota{}, false
	}
	quota, ok := normalize(raw, time.Now())
	if !ok {
		return store.AccountQuota{}, false
	}
	if autoName != nil {
		if candidate := autoName(raw); candidate != "" {
			a.applyAutoAccountName(id, candidate)
		}
	}
	if err := a.store.UpdateBrowserQuota(id, quota); err != nil {
		logging.Log.Warning("保存%s账号状态失败: %v", platformLabel, err)
		return store.AccountQuota{}, false
	}
	if cur, ok := a.browserByID(id); ok && (!cur.IsLoggedIn || accountNeedsLogin(cur)) {
		a.confirmLogin(id, true)
	}
	a.refreshBrowsers()
	a.emit("browsers", "workbench", "shell")
	return quota, true
}

func (a *App) applyQwenStatus(id int64, raw cdp.QwenStatus) (store.AccountQuota, bool) {
	return applyNormalizedAccountQuota(a, id, "千问", raw, cdp.NormalizeQwenStatus, nil)
}

func (a *App) applyDoubaoStatus(id int64, raw cdp.DoubaoStatus) (store.AccountQuota, bool) {
	return applyNormalizedAccountQuota(a, id, "豆包", raw, cdp.NormalizeDoubaoStatus, nil)
}

func (a *App) applyGeminiStatus(id int64, raw cdp.GeminiStatus) (store.AccountQuota, bool) {
	return applyNormalizedAccountQuota(a, id, "Gemini", raw, cdp.NormalizeGeminiStatus, func(st cdp.GeminiStatus) string {
		if candidate := cdp.SanitizeAccountUsername(st.Username); candidate != "" {
			return candidate
		}
		return cdp.SanitizeAccountUsername(st.Email)
	})
}

func (a *App) applyJimengStatus(id int64, raw cdp.JimengStatus) (store.AccountQuota, bool) {
	return applyNormalizedAccountQuota(a, id, "即梦", raw, cdp.NormalizeJimengStatus, func(st cdp.JimengStatus) string {
		return cdp.SanitizeAccountUsername(st.Username)
	})
}

// probeRunningAccountStatuses 异步刷新当前已在运行中的豆包、千问、Gemini 与即梦账号状态（不额外启动已关闭的浏览器）。
func (a *App) probeRunningAccountStatuses() {
	if a == nil || a.store == nil || a.manager == nil || a.running {
		return
	}
	var targets []store.Browser
	staleCaps := map[string]bool{}
	now := time.Now()
	for _, b := range a.browserRows {
		if store.OutputCapsSupportedPlatform(b.Platform) && a.manager.IsRunning(b.ID) {
			targets = append(targets, b)
			if a.outputCapsStale(b.Platform, now) {
				staleCaps[b.Platform] = true
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	if !a.qwenLiveProbing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.qwenLiveProbing.Store(false)
		probedCaps := map[string]bool{}
		for _, row := range targets {
			if a.isQuitting() {
				return
			}
			ep := loginEndpoint(row)
			if ep == "" {
				continue
			}
			timeout := 6 * time.Second
			if row.Platform == "Gemini" || row.Platform == "即梦" {
				timeout = 8 * time.Second
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			switch row.Platform {
			case "千问":
				st, err := a.probeQwenStatus(ctx, ep)
				cancel()
				if err == nil && st.OK {
					id := row.ID
					a.postUI(func() { a.applyQwenStatus(id, st) })
				}
			case "豆包":
				st, err := a.probeDoubaoStatus(ctx, ep)
				cancel()
				if err == nil && st.OK {
					id := row.ID
					a.postUI(func() { a.applyDoubaoStatus(id, st) })
				}
			case "Gemini":
				st, err := a.probeGeminiStatus(ctx, ep)
				cancel()
				if err == nil && st.OK {
					id := row.ID
					a.postUI(func() { a.applyGeminiStatus(id, st) })
				}
			case "即梦":
				st, err := a.probeJimengStatus(ctx, ep)
				cancel()
				if err == nil && st.OK {
					id := row.ID
					a.postUI(func() { a.applyJimengStatus(id, st) })
				}
			default:
				cancel()
			}
			if staleCaps[row.Platform] && !probedCaps[row.Platform] && !a.isQuitting() {
				probedCaps[row.Platform] = true
				a.piggybackOutputCaps(context.Background(), row.Platform, ep)
			}
		}
	}()
}

// syncQwenStatus 批量或单个同步千问账号的实时积分、刷新时间、会员与并发上限。
func (a *App) syncQwenStatus(ids []int64) error {
	return a.syncAccountStatus(ids, "千问")
}

// syncGeminiStatus 批量或单个同步 Gemini 账号的实时剩余额度、刷新时间、套餐与用户名。
func (a *App) syncGeminiStatus(ids []int64) error {
	return a.syncAccountStatus(ids, "Gemini")
}

// syncJimengStatus 批量或单个同步即梦账号的实时积分、会员与用户名。
func (a *App) syncJimengStatus(ids []int64) error {
	return a.syncAccountStatus(ids, "即梦")
}

func runSyncAccountItem[T any](
	a *App,
	runCtx context.Context,
	row store.Browser,
	batch *browserBatchRun,
	totalUpdated *atomic.Int64,
	label string,
	syncOne func(context.Context, store.Browser) (T, string, error),
	isOK func(T) bool,
	emptyErr string,
	apply func(int64, T) (store.AccountQuota, bool),
	logSuccess func(store.AccountQuota),
) (bool, error) {
	raw, scrapedName, err := syncOne(runCtx, row)
	if err == nil && !isOK(raw) {
		err = errors.New(emptyErr)
	}
	if err != nil {
		return false, err
	}
	var quota store.AccountQuota
	var applied bool
	a.syncUI(func() {
		if scrapedName != "" {
			a.applySyncedAccountName(row.ID, scrapedName)
		}
		quota, applied = apply(row.ID, raw)
		if applied {
			batch.updated++
		}
		a.finishBrowserOperation(row.ID, nil)
		a.emit("browsers", "workbench", "shell")
	})
	if applied {
		totalUpdated.Add(1)
		logSuccess(quota)
	}
	return true, nil
}

// syncAccountStatus 批量或单个同步豆包/千问/Gemini/即梦账号的实时额度、套餐与限流状态。
// platformFilter 为空时支持豆包、千问、Gemini 与即梦全部账号；ids 为空时同步该范围内的全部账号。
func (a *App) syncAccountStatus(ids []int64, platformFilter string) error {
	if a.running {
		return errors.New("任务运行中，任务完成后会自动刷新账号状态")
	}
	if a.syncQwenCancel != nil || (a.browserBatch != nil && a.browserBatch.opKind() == "syncing_status") {
		return errors.New("正在同步账号状态，请等待完成或先停止")
	}
	if a.syncNamesCancel != nil || (a.browserBatch != nil && a.browserBatch.opKind() == "syncing") {
		return errors.New("正在同步账号用户名，请等待完成后再同步状态")
	}
	if a.clearHistoryCancel != nil || (a.browserBatch != nil && a.browserBatch.opKind() == "clearing") {
		return errors.New("正在清理聊天历史，请等待完成后再同步状态")
	}
	if a.probeImageCancel != nil || (a.browserBatch != nil && a.browserBatch.opKind() == "probing_image") {
		return errors.New("正在检测豆包生图能力，请等待完成后再同步状态")
	}

	supportsPlatform := func(plat string) bool {
		if platformFilter != "" {
			return plat == platformFilter
		}
		spec, ok := provider.ByName(plat)
		return ok && spec.QuotaTracked
	}

	var requested []store.Browser
	seen := map[int64]bool{}
	if len(ids) > 0 {
		for _, id := range ids {
			if id <= 0 || seen[id] {
				continue
			}
			if row, ok := a.browserByID(id); ok && supportsPlatform(row.Platform) {
				seen[id] = true
				requested = append(requested, row)
			}
		}
	} else {
		for _, row := range a.browserRows {
			if supportsPlatform(row.Platform) && !seen[row.ID] {
				seen[row.ID] = true
				requested = append(requested, row)
			}
		}
	}
	if len(requested) == 0 {
		if platformFilter != "" {
			return fmt.Errorf("当前没有可同步状态的%s账号", platformFilter)
		}
		return errors.New("当前没有可同步状态的豆包、千问、Gemini 或即梦账号")
	}
	var targets []store.Browser
	for _, row := range requested {
		if a.clearHistoryAllowed(row) {
			targets = append(targets, row)
		}
	}
	if len(targets) == 0 {
		return errors.New("所选账号当前正在操作中，请稍后再试")
	}
	for _, row := range targets {
		hasStub := (row.Platform == "千问" && a.syncQwenStatusFn != nil) ||
			(row.Platform == "豆包" && a.syncDoubaoStatusFn != nil) ||
			(row.Platform == "Gemini" && a.syncGeminiStatusFn != nil) ||
			(row.Platform == "即梦" && a.syncJimengStatusFn != nil)
		if !hasStub && a.manager == nil {
			return errors.New("没有受管浏览器管理器，无法同步账号状态")
		}
	}
	if a.browserPending == nil {
		a.browserPending = map[int64]browserOperation{}
	}

	groups := map[string][]store.Browser{}
	var order []string
	for _, row := range targets {
		if _, ok := groups[row.Platform]; !ok {
			order = append(order, row.Platform)
		}
		groups[row.Platform] = append(groups[row.Platform], row)
	}
	statusLabel := platformFilter
	if statusLabel == "" {
		if len(order) == 1 {
			statusLabel = order[0]
		} else {
			statusLabel = "账号"
		}
	}

	batch := &browserBatchRun{
		kind:        "syncing_status",
		statusLabel: statusLabel,
		total:       len(targets),
		skipped:     len(requested) - len(targets),
	}
	for _, row := range targets {
		a.browserPending[row.ID] = browserOperation{kind: "syncing_status", batch: batch}
	}
	runCtx, cancel := context.WithCancel(context.Background())
	a.browserBatch = batch
	a.syncQwenCancel = cancel
	a.emit("browsers", "workbench")

	go func() {
		defer func() {
			cancel()
			a.postUI(func() {
				if a.browserBatch == batch {
					a.browserBatch = nil
				}
				a.syncQwenCancel = nil
				for _, row := range targets {
					if op, ok := a.browserPending[row.ID]; ok && op.batch == batch {
						delete(a.browserPending, row.ID)
					}
				}
				a.refreshBrowsers()
				a.emit("browsers", "workbench", "shell")
			})
		}()

		var totalUpdated atomic.Int64
		var totalFailed atomic.Int64
		var firstErrMu sync.Mutex
		var firstErrMsg string
		recordFailure := func(err error) {
			if err == nil || errors.Is(err, context.Canceled) {
				return
			}
			totalFailed.Add(1)
			firstErrMu.Lock()
			if firstErrMsg == "" {
				firstErrMsg = err.Error()
			}
			firstErrMu.Unlock()
		}
		var wg sync.WaitGroup
		for _, plat := range order {
			list := groups[plat]
			wg.Add(1)
			go func(rows []store.Browser) {
				defer wg.Done()
				for _, row := range rows {
					if runCtx.Err() != nil {
						a.postUI(func() {
							a.finishBrowserOperation(row.ID, context.Canceled)
							a.emit("browsers", "workbench")
						})
						continue
					}
					label := fmt.Sprintf("%s/%s", row.Platform, accountLabel(row))
					a.postUI(func() {
						batch.current = label
						a.emit("browsers", "workbench")
					})

					var handled bool
					var err error
					switch row.Platform {
					case "千问":
						handled, err = runSyncAccountItem(a, runCtx, row, batch, &totalUpdated, label,
							a.syncOneQwenStatus, func(st cdp.QwenStatus) bool { return st.OK },
							"未能从千问页面读取到积分或会员状态", a.applyQwenStatus,
							func(quota store.AccountQuota) {
								logging.Log.Success("账号[%s] 状态已同步：剩余 %d/%d 积分（%s）", label, quota.CreditsRemain, quota.CreditsTotal, quota.MemberName)
							})
					case "豆包":
						handled, err = runSyncAccountItem(a, runCtx, row, batch, &totalUpdated, label,
							a.syncOneDoubaoStatus, func(st cdp.DoubaoStatus) bool { return st.OK },
							"未能从豆包页面读取到订阅或额度状态", a.applyDoubaoStatus,
							func(quota store.AccountQuota) {
								if quota.CreditsRemain >= 0 {
									logging.Log.Success("账号[%s] 状态已同步：%s · 剩余 %d 额度", label, quota.MemberName, quota.CreditsRemain)
								} else if quota.PlatformLimited {
									logging.Log.Warning("账号[%s] 状态已同步：%s · 已触发限额", label, quota.MemberName)
								} else {
									logging.Log.Success("账号[%s] 状态已同步：%s · 窗口已用 %d%%", label, quota.MemberName, max(quota.UsagePercent, 0))
								}
							})
					case "Gemini":
						handled, err = runSyncAccountItem(a, runCtx, row, batch, &totalUpdated, label,
							a.syncOneGeminiStatus, func(st cdp.GeminiStatus) bool { return st.OK },
							"未能从 Gemini 页面读取到剩余额度或订阅状态", a.applyGeminiStatus,
							func(quota store.AccountQuota) {
								if quota.CreditsRemain >= 0 && (quota.CreditsCycle == cdp.GeminiQuotaCycleFiveHour || quota.CreditsCycle == cdp.GeminiQuotaCycleWeekly) {
									logging.Log.Success("账号[%s] 状态已同步：%s · 剩余 %d%%", label, quota.MemberName, quota.CreditsRemain)
								} else if quota.CreditsRemain >= 0 {
									logging.Log.Success("账号[%s] 状态已同步：%s · 剩余 %d", label, quota.MemberName, quota.CreditsRemain)
								} else {
									logging.Log.Success("账号[%s] 状态已同步：%s", label, quota.MemberName)
								}
							})
					case "即梦":
						handled, err = runSyncAccountItem(a, runCtx, row, batch, &totalUpdated, label,
							a.syncOneJimengStatus, func(st cdp.JimengStatus) bool { return st.OK },
							"未能从即梦页面读取到积分或账号状态", a.applyJimengStatus,
							func(quota store.AccountQuota) {
								if quota.CreditsRemain >= 0 {
									logging.Log.Success("账号[%s] 状态已同步：剩余 %d 积分（%s · %d分/张）", label, quota.CreditsRemain, quota.MemberName, max(quota.CreditCost, 1))
								} else {
									logging.Log.Success("账号[%s] 状态已同步：%s", label, quota.MemberName)
								}
							})
					}
					if handled {
						continue
					}
					if errors.Is(err, context.Canceled) {
						logging.Log.Info("账号[%s] 状态同步已停止", label)
					} else if err != nil {
						recordFailure(err)
						logging.Log.Warning("账号[%s] 同步状态失败：%v", label, err)
					}
					a.postUI(func() {
						a.finishBrowserOperation(row.ID, err)
						a.emit("browsers", "workbench")
					})
				}
			}(list)
		}
		wg.Wait()
		if runCtx.Err() == nil {
			updated := totalUpdated.Load()
			failed := totalFailed.Load()
			logging.Log.Info("%s状态同步结束：共处理 %d 个账号，已更新 %d 个", statusLabel, len(targets), updated)
			firstErrMu.Lock()
			errMsg := firstErrMsg
			firstErrMu.Unlock()
			a.postUI(func() {
				switch {
				case failed > 0 && updated == 0:
					if failed == 1 && errMsg != "" {
						a.pushToast("error", fmt.Sprintf("%s状态同步失败：%s", statusLabel, errMsg))
					} else if errMsg != "" {
						a.pushToast("error", fmt.Sprintf("%s状态同步失败（%d 个）：%s", statusLabel, failed, errMsg))
					} else {
						a.pushToast("error", fmt.Sprintf("%s状态同步失败（%d 个）", statusLabel, failed))
					}
				case failed > 0 && updated > 0:
					a.pushToast("warning", fmt.Sprintf("%s状态同步完成：已更新 %d/%d 个，失败 %d 个", statusLabel, updated, len(targets), failed))
				case updated > 0:
					if len(targets) == 1 {
						a.pushToast("success", fmt.Sprintf("%s状态已同步", statusLabel))
					} else {
						a.pushToast("success", fmt.Sprintf("已同步 %d 个%s账号状态", updated, statusLabel))
					}
				}
			})
		}
	}()
	return nil
}

func (a *App) stopSyncQwenStatus() {
	if a.syncQwenCancel != nil {
		a.syncQwenCancel()
		logging.Log.Info("已请求停止同步账号状态")
	}
}

func (a *App) stopSyncGeminiStatus() {
	a.stopSyncQwenStatus()
}

func (a *App) stopSyncJimengStatus() {
	a.stopSyncQwenStatus()
}

func syncOneProviderStatus[T any](
	a *App,
	ctx context.Context,
	b store.Browser,
	platform string,
	stub func(context.Context, store.Browser) (T, error),
	stubName func(T) string,
	poll func(context.Context, string) (T, string, error),
	isOK func(T) bool,
	postProbe func(context.Context, string, bool, *T),
) (T, string, error) {
	if stub != nil {
		st, err := stub(ctx, b)
		name := ""
		if stubName != nil {
			name = stubName(st)
		}
		return st, name, err
	}
	ws, wasRunning, cleanup, err := a.openStatusProbeBrowser(ctx, b)
	if err != nil {
		var zero T
		return zero, "", err
	}
	defer cleanup()
	st, scraped, err := poll(ctx, ws)
	if err == nil && isOK(st) && postProbe != nil {
		postProbe(ctx, ws, wasRunning, &st)
	}
	if err == nil && isOK(st) {
		a.piggybackOutputCaps(ctx, platform, ws)
	}
	return st, scraped, err
}

func (a *App) syncOneQwenStatus(ctx context.Context, b store.Browser) (cdp.QwenStatus, string, error) {
	return syncOneProviderStatus(a, ctx, b, "千问", a.syncQwenStatusFn, nil, a.pollQwenStatus,
		func(st cdp.QwenStatus) bool { return st.OK }, nil)
}

func (a *App) syncOneDoubaoStatus(ctx context.Context, b store.Browser) (cdp.DoubaoStatus, string, error) {
	return syncOneProviderStatus(a, ctx, b, "豆包", a.syncDoubaoStatusFn, nil, a.pollDoubaoStatus,
		func(st cdp.DoubaoStatus) bool { return st.OK }, nil)
}

func (a *App) syncOneGeminiStatus(ctx context.Context, b store.Browser) (cdp.GeminiStatus, string, error) {
	return syncOneProviderStatus(a, ctx, b, "Gemini", a.syncGeminiStatusFn, func(st cdp.GeminiStatus) string {
		if name := cdp.SanitizeAccountUsername(st.Username); name != "" {
			return name
		}
		return cdp.SanitizeAccountUsername(st.Email)
	}, a.pollGeminiStatus, func(st cdp.GeminiStatus) bool { return st.OK }, nil)
}

func (a *App) syncOneJimengStatus(ctx context.Context, b store.Browser) (cdp.JimengStatus, string, error) {
	return syncOneProviderStatus(a, ctx, b, "即梦", a.syncJimengStatusFn, func(st cdp.JimengStatus) string {
		return cdp.SanitizeAccountUsername(st.Username)
	}, a.pollJimengStatus, func(st cdp.JimengStatus) bool { return st.OK },
		func(ctx context.Context, ws string, wasRunning bool, st *cdp.JimengStatus) {
			// 若是后台临时拉起的同步浏览器，且网页尚未停留在目标生图模型（Seedream 4.7 · 2K），
			// 自动切换到目标模型读取网页实际显示的每张积分单价，避免停留在页面默认 Seedream 5.5 导致单价失准。
			if !wasRunning && (!st.CostModelMatched || st.CreditCost <= 0) {
				costCtx, costCancel := context.WithTimeout(ctx, 6*time.Second)
				if cost, cErr := a.probeJimengTargetModelCost(costCtx, ws); cErr == nil && cost > 0 {
					st.CreditCost = cost
					st.Model = cdp.JimengTargetModel
					st.Resolution = strings.ToUpper(cdp.JimengTargetResolution)
					st.CostModelMatched = true
				}
				costCancel()
			}
		})
}

func (a *App) openStatusProbeBrowser(ctx context.Context, b store.Browser) (string, bool, func(), error) {
	plat := strategy.Factory(b.Platform)
	if plat == nil {
		return "", false, func() {}, fmt.Errorf("不支持的平台：%s", b.Platform)
	}
	if a.manager == nil {
		return "", false, func() {}, errors.New("受管浏览器管理器未初始化")
	}
	a.pushProxy()
	wasRunning := a.manager.IsRunning(b.ID)
	ws, err := a.manager.StartView(ctx, b, a.dataRoot, plat.HomeURL())
	if err != nil {
		return "", false, func() {}, fmt.Errorf("打开内置浏览器失败: %w", err)
	}
	cleanup := func() {}
	if !wasRunning {
		cleanup = func() {
			a.manager.Stop(b.ID)
			if a.store != nil {
				a.store.SetRunning(b.ID, a.manager.IsRunning(b.ID))
			}
		}
	}
	openCtx, openCancel := context.WithTimeout(ctx, 20*time.Second)
	err = cdp.OpenURLBackground(openCtx, ws, plat.HomeURL())
	openCancel()
	if err != nil {
		cleanup()
		return "", false, func() {}, fmt.Errorf("打开%s页面失败: %w", b.Platform, err)
	}
	return ws, wasRunning, cleanup, nil
}

type statusPollConfig[T any] struct {
	budget           time.Duration
	probeTimeout     time.Duration
	timeoutMessage   string
	allowUnknown     bool
	logTimeoutDetail bool
	probe            func(context.Context, string) (T, error)
	isOK             func(T) bool
	acceptUnknown    func(T) bool
	resolveName      func(context.Context, string, *T) string
}

func pollProviderStatus[T any](ctx context.Context, endpoint, home string, cfg statusPollConfig[T]) (T, string, error) {
	var zero T
	startedAt := time.Now()
	deadline := startedAt.Add(cfg.budget)
	outCount := 0
	var lastUnknownProbe time.Time
	lastState := "unknown"
	var lastErr error

	tryProbe := func(unknownFallback bool) (T, string, bool) {
		rem := time.Until(deadline)
		if rem <= 0 {
			return zero, "", false
		}
		statusCtx, statusCancel := context.WithTimeout(ctx, min(cfg.probeTimeout, rem))
		st, err := cfg.probe(statusCtx, endpoint)
		statusCancel()
		if err != nil {
			lastErr = err
			return zero, "", false
		}
		if !cfg.isOK(st) {
			return zero, "", false
		}
		if unknownFallback && cfg.acceptUnknown != nil && !cfg.acceptUnknown(st) {
			return zero, "", false
		}
		scraped := ""
		if cfg.resolveName != nil {
			scraped = cfg.resolveName(ctx, endpoint, &st)
		} else {
			nameCtx, nameCancel := context.WithTimeout(ctx, 4*time.Second)
			if name, nErr := cdp.ProbeAccountUsername(nameCtx, endpoint, home); nErr == nil {
				scraped = cdp.SanitizeAccountUsername(name)
			}
			nameCancel()
		}
		return st, scraped, true
	}

	for {
		if ctx.Err() != nil {
			return zero, "", ctx.Err()
		}
		loginCtx, loginCancel := context.WithTimeout(ctx, min(6*time.Second, max(time.Second, time.Until(deadline))))
		state, err := cdp.ProbeLogin(loginCtx, endpoint, home)
		loginCancel()
		if err != nil {
			lastErr = err
		} else {
			state = cdp.NormalizeLoginState(state)
			lastState = state
			switch state {
			case "out":
				outCount++
				if outCount >= 2 {
					return zero, "", errors.New("账号未登录，请先打开登录")
				}
			case cdp.RegionBlocked:
				return zero, "", errors.New("当前地区受限，请检查代理设置")
			case "challenge":
				return zero, "", errors.New("触发安全验证，请先打开账号处理验证")
			case "in":
				outCount = 0
				if st, scraped, ok := tryProbe(false); ok {
					return st, scraped, nil
				}
			case "unknown":
				if cfg.allowUnknown && time.Since(startedAt) >= 2*time.Second && time.Since(lastUnknownProbe) >= 2*time.Second {
					lastUnknownProbe = time.Now()
					if st, scraped, ok := tryProbe(true); ok {
						return st, scraped, nil
					}
				}
			}
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if cfg.logTimeoutDetail {
				if lastErr != nil {
					logging.Log.Warning("Gemini 状态探测超时（最后登录态=%s，最后错误=%v）", lastState, lastErr)
				} else {
					logging.Log.Warning("Gemini 状态探测超时（最后登录态=%s）", lastState)
				}
			}
			return zero, "", errors.New(cfg.timeoutMessage)
		}
		timer := time.NewTimer(min(400*time.Millisecond, remaining))
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, "", ctx.Err()
		case <-timer.C:
		}
	}
}

func (a *App) pollQwenStatus(ctx context.Context, endpoint string) (cdp.QwenStatus, string, error) {
	return pollProviderStatus(ctx, endpoint, provider.MustByID(provider.Qianwen).HomeURL, statusPollConfig[cdp.QwenStatus]{
		budget:         20 * time.Second,
		probeTimeout:   8 * time.Second,
		timeoutMessage: "读取千问状态超时，请稍后重试",
		probe:          a.probeQwenStatus,
		isOK:           func(st cdp.QwenStatus) bool { return st.OK },
	})
}

func (a *App) pollDoubaoStatus(ctx context.Context, endpoint string) (cdp.DoubaoStatus, string, error) {
	return pollProviderStatus(ctx, endpoint, provider.MustByID(provider.Doubao).HomeURL, statusPollConfig[cdp.DoubaoStatus]{
		budget:         20 * time.Second,
		probeTimeout:   8 * time.Second,
		timeoutMessage: "读取豆包状态超时，请稍后重试",
		probe:          a.probeDoubaoStatus,
		isOK:           func(st cdp.DoubaoStatus) bool { return st.OK },
	})
}

func geminiStatusHasIdentityOrMeter(st cdp.GeminiStatus) bool {
	if !st.OK {
		return false
	}
	return st.HasFiveHour || st.HasWeekly || st.HasCredits ||
		strings.TrimSpace(st.Username) != "" || strings.TrimSpace(st.Email) != ""
}

func (a *App) pollGeminiStatus(ctx context.Context, endpoint string) (cdp.GeminiStatus, string, error) {
	home := provider.MustByID(provider.Gemini).HomeURL
	return pollProviderStatus(ctx, endpoint, home, statusPollConfig[cdp.GeminiStatus]{
		budget:           30 * time.Second,
		probeTimeout:     12 * time.Second,
		timeoutMessage:   "读取 Gemini 状态超时，请稍后重试",
		allowUnknown:     true,
		logTimeoutDetail: true,
		probe:            a.probeGeminiStatus,
		isOK:             func(st cdp.GeminiStatus) bool { return st.OK },
		acceptUnknown:    geminiStatusHasIdentityOrMeter,
		resolveName: func(ctx context.Context, endpoint string, st *cdp.GeminiStatus) string {
			scraped := cdp.SanitizeAccountUsername(st.Username)
			if scraped == "" {
				nameCtx, nameCancel := context.WithTimeout(ctx, 4*time.Second)
				if name, nErr := cdp.ProbeAccountUsername(nameCtx, endpoint, home); nErr == nil {
					scraped = cdp.SanitizeAccountUsername(name)
				}
				nameCancel()
			}
			if scraped == "" {
				scraped = cdp.SanitizeAccountUsername(st.Email)
			}
			if scraped != "" {
				st.Username = scraped
			}
			return scraped
		},
	})
}

func (a *App) pollJimengStatus(ctx context.Context, endpoint string) (cdp.JimengStatus, string, error) {
	home := provider.MustByID(provider.Jimeng).HomeURL
	return pollProviderStatus(ctx, endpoint, home, statusPollConfig[cdp.JimengStatus]{
		budget:         25 * time.Second,
		probeTimeout:   8 * time.Second,
		timeoutMessage: "读取即梦状态超时，请稍后重试",
		allowUnknown:   true,
		probe:          a.probeJimengStatus,
		isOK:           func(st cdp.JimengStatus) bool { return st.OK },
		acceptUnknown: func(st cdp.JimengStatus) bool {
			return st.HasCredits || strings.TrimSpace(st.Username) != ""
		},
		resolveName: func(ctx context.Context, endpoint string, st *cdp.JimengStatus) string {
			scraped := cdp.SanitizeAccountUsername(st.Username)
			if scraped == "" {
				nameCtx, nameCancel := context.WithTimeout(ctx, 4*time.Second)
				if name, nErr := cdp.ProbeAccountUsername(nameCtx, endpoint, home); nErr == nil {
					scraped = cdp.SanitizeAccountUsername(name)
				}
				nameCancel()
			}
			if scraped != "" {
				st.Username = scraped
			}
			return scraped
		},
	})
}
