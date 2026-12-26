package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

func workspacePageKey(page int) string {
	if page == pageFission {
		return store.PageFission
	}
	if page == pageWash {
		return store.PageWash
	}
	return store.PageGen
}

func workspacePageKeyFor(platform string, page int) string {
	id := provider.Doubao
	if spec, ok := provider.ByName(platform); ok {
		id = spec.ID
	}
	return store.SessionPageKey(id, workspacePageKey(page))
}

func (a *App) sessionIDFor(platform string, page int) int64 {
	if platform != a.selectedPlatform() {
		ws := a.platformSpaces[platform]
		if page == pageFission {
			return ws.fissionSession
		}
		if page == pageWash {
			return ws.washSession
		}
		return ws.genSession
	}
	if page == pageFission {
		return a.fissionSession
	}
	if page == pageWash {
		return a.washSession
	}
	return a.genSession
}

func (a *App) setSessionIDFor(platform string, page int, id int64) {
	if platform != a.selectedPlatform() {
		if a.platformSpaces == nil {
			a.platformSpaces = map[string]platformWorkspace{}
		}
		ws, ok := a.platformSpaces[platform]
		if !ok {
			ws = defaultPlatformWorkspace(platform)
		}
		if page == pageFission {
			ws.fissionSession = id
		} else if page == pageWash {
			ws.washSession = id
		} else {
			ws.genSession = id
		}
		a.platformSpaces[platform] = ws
		return
	}
	if page == pageFission {
		a.fissionSession = id
		return
	}
	if page == pageWash {
		a.washSession = id
		return
	}
	a.genSession = id
}

func (a *App) persistWorkspace(page int) bool {
	return a.persistWorkspaceFor(a.selectedPlatform(), page)
}

func (a *App) stopRunPersistTimer() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.runPersistTimer != nil {
		a.runPersistTimer.Stop()
		a.runPersistTimer = nil
	}
	a.mu.Unlock()
}

func (a *App) ensureRunPersistTimer() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.quitting || a.runPersistTimer != nil {
		a.mu.Unlock()
		return
	}
	wait := runPersistCoalesceWindow
	if wait <= 0 {
		wait = time.Millisecond
	}
	var timer *time.Timer
	timer = time.AfterFunc(wait, func() {
		a.mu.Lock()
		if a.runPersistTimer == timer {
			a.runPersistTimer = nil
		}
		quitting := a.quitting
		a.mu.Unlock()
		if !quitting {
			a.postUI(a.flushRunWorkspaceUpdate)
		}
	})
	a.runPersistTimer = timer
	a.mu.Unlock()
}

func (a *App) scheduleRunWorkspaceUpdate(page int) {
	a.scheduleRunWorkspaceUpdateFor(a.selectedPlatform(), page)
}

func (a *App) scheduleRunWorkspaceUpdateFor(platform string, page int) {
	if a == nil {
		return
	}
	if a.runPersistDirty == nil {
		a.runPersistDirty = map[workspaceSlot]struct{}{}
	}
	a.runPersistDirty[workspaceSlot{platform: platform, page: page}] = struct{}{}
	a.runEmitPending = true
	if a.inFlush.Load() {
		a.flushEmitted.Store(true)
	}
}

func (a *App) flushRunWorkspaceUpdate() {
	if a == nil {
		return
	}
	a.stopRunPersistTimer()
	if a.isQuitting() {
		return
	}
	if len(a.runPersistDirty) > 0 {
		slots := make([]workspaceSlot, 0, len(a.runPersistDirty))
		for sl := range a.runPersistDirty {
			slots = append(slots, sl)
		}
		slices.SortFunc(slots, func(x, y workspaceSlot) int {
			if x.platform != y.platform {
				return strings.Compare(x.platform, y.platform)
			}
			return x.page - y.page
		})
		clear(a.runPersistDirty)
		for _, sl := range slots {
			a.persistWorkspaceFor(sl.platform, sl.page)
		}
	}
	if a.runEmitPending {
		a.runEmitPending = false
		a.emit("workbench")
	}
}

func (a *App) cancelRunWorkspaceUpdate() {
	if a == nil {
		return
	}
	a.stopRunPersistTimer()
	clear(a.runPersistDirty)
	a.runEmitPending = false
}

func (a *App) persistWorkspaceFor(platform string, page int) bool {
	if a == nil || a.store == nil || a.workspaceReadError(platform, page) != "" {
		return false
	}
	a.workspaceWrites++
	st := a.stateOfFor(platform, page)
	sess := store.Session{
		ID:       a.sessionIDFor(platform, page),
		Page:     workspacePageKeyFor(platform, page),
		Prompts:  st.prompts,
		Sources:  a.washSourcesForSave(page, st),
		Progress: st.progress,
		ProgText: st.progText,
		Updated:  time.Now().Unix(),
	}
	slot := workspaceSlot{platform: platform, page: page}
	queue := a.workspaceQueue(platform, page)
	items := a.tasksForSession(slot, queue)
	id, err := a.store.SaveActive(sess, items)
	if err != nil {
		logging.Log.Warning("保存工作区失败: %v", err)
		return false
	}
	a.setSessionIDFor(platform, page, id)
	a.rememberStamps(slot, items, queue)
	return true
}

func (a *App) washSourcesForSave(page int, st pageState) []store.SessionSource {
	if page != pageWash {
		out := make([]store.SessionSource, 0, len(st.sources))
		for _, si := range st.sources {
			out = append(out, store.SessionSource{Path: si.Path})
		}
		return out
	}
	out := make([]store.SessionSource, 0, len(st.sources))
	for _, si := range st.sources {
		out = append(out, store.SessionSource{
			Path:   si.Path,
			Washed: si.Washed,
			Output: si.WashOutput,
		})
	}
	return out
}

func (a *App) workspaceReadError(platform string, page int) string {
	return a.unreadableWorkspaces[workspaceSlot{platform: platform, page: page}]
}

func (a *App) canEditWorkspace(platform string, page int) bool {
	if message := a.workspaceReadError(platform, page); message != "" {
		a.pushToast("error", message)
		return false
	}
	return true
}

func (a *App) restoreWorkspaceFor(platform string, page int) {
	if a == nil || a.store == nil {
		return
	}
	sess, items, ok, err := a.store.ActiveSession(workspacePageKeyFor(platform, page))
	slot := workspaceSlot{platform: platform, page: page}
	if err != nil {
		if a.unreadableWorkspaces == nil {
			a.unreadableWorkspaces = make(map[workspaceSlot]string)
		}
		a.unreadableWorkspaces[slot] = fmt.Sprintf("%s%s工作区读取失败，已暂停编辑和保存。请查看日志，修复后重新打开图来。", platform, pageLabel(page))
		logging.Log.Warning("读取 %s %s 工作区失败: %v", platform, pageLabel(page), err)
		return
	}
	delete(a.unreadableWorkspaces, slot)
	if !ok {
		return
	}
	a.rememberStamps(slot, items, nil)
	a.applySessionFor(platform, page, sess, items)
}

func (a *App) applySessionFor(platform string, page int, sess store.Session, items []store.SessionTask) {
	a.setSessionIDFor(platform, page, sess.ID)
	queue := queueFromSession(items)
	interrupted := 0
	for _, task := range queue {
		if task.Status == tasks.StatusNeedsReview && task.RequiresIndividualReview() {
			interrupted++
		}
	}
	if interrupted > 0 {
		sess.Progress = float64(len(queue)-interrupted) / float64(len(queue))
		sess.ProgText = taskResultSummary(queue)
	}
	a.onWorkspace(platform, page, func() {
		a.prompts = sess.Prompts
		switch page {
		case pageWash:
			if strings.TrimSpace(a.prompts) == "" {
				a.prompts = a.defaultWashPrompt()
			}
			a.washPromptChoice = choosePromptLabel
		case pageFission:
			a.fissionPromptChoice = choosePromptLabel
			a.syncFissionPrompt()
		}
		if len(sess.Sources) > 0 {
			a.sources = make([]sourceImage, 0, len(sess.Sources))
			for _, src := range sess.Sources {
				image := sourceImage{Path: src.Path}
				switch page {
				case pageHome:
					image.Hash, _ = hashImageFile(src.Path)
				case pageWash:
					image.Washed, image.WashOutput = src.Washed, src.Output
				}
				a.sources = append(a.sources, image)
			}
		}
		a.srcSel = -1
		a.queue = queue
		if page == pageWash {
			a.applyWashQueue(queue)
		}
		a.progress, a.progText = sess.Progress, sess.ProgText
	})
}

func (a *App) workspaceQueue(platform string, page int) []tasks.Task {
	if a.running && a.useRunView && a.runPage == page && (a.runPlatform == "" || a.runPlatform == platform) && a.engine != nil {
		if view := a.engine.View(); view != nil {
			return mergeRetryQueue(a.retryBase, view.Snapshot())
		}
	}
	return a.stateOfFor(platform, page).queue
}

func (a *App) tasksForSession(slot workspaceSlot, items []tasks.Task) []store.SessionTask {
	now := time.Now().Unix()
	var acctNames map[int64]string
	loadedAccounts := false
	lookupAccount := func(id int64) string {
		if id <= 0 {
			return ""
		}
		if !loadedAccounts {
			loadedAccounts = true
			rows := a.configuredBrowsers()
			acctNames = make(map[int64]string, len(rows))
			for _, b := range rows {
				acctNames[b.ID] = accountLabel(b)
			}
		}
		return acctNames[id]
	}
	out := make([]store.SessionTask, 0, len(items))
	for i, t := range items {
		outputs := joinPaths(t.Results)
		source := taskSource(t)
		stored := t.Status
		if t.Status == tasks.StatusNeedsReview && t.InterruptedFrom != nil {
			stored = *t.InterruptedFrom
		}
		acct := strings.TrimSpace(t.AccountName)
		if acct == "" {
			acct = lookupAccount(t.BrowserID)
		}
		record := store.SessionTask{
			Ord:          i + 1,
			Platform:     t.Platform,
			AccountID:    t.BrowserID,
			AccountName:  acct,
			Prompt:       t.Prompt,
			Source:       source,
			Status:       string(stored),
			Outputs:      outputs,
			Error:        t.Error,
			ElapsedMS:    t.Elapsed.Milliseconds(),
			At:           now,
			Undispatched: t.Undispatched,
			QualityNote:  t.QualityNote,
		}
		if at, ok := a.stamps[slot][stampKey(recordIndex(t.Index, i), record)]; ok {
			record.At = at
		}
		out = append(out, record)
	}
	return out
}

func (a *App) sessionAccountName(task tasks.Task) string {
	if name := strings.TrimSpace(task.AccountName); name != "" {
		return name
	}
	if task.BrowserID > 0 {
		for _, b := range a.configuredBrowsers() {
			if b.ID == task.BrowserID {
				return accountLabel(b)
			}
		}
	}
	return ""
}

func queueFromSession(items []store.SessionTask) []tasks.Task {
	out := make([]tasks.Task, 0, len(items))
	for i, item := range items {
		t := tasks.Task{
			Index:        i + 1,
			Platform:     item.Platform,
			BrowserID:    item.AccountID,
			AccountName:  item.AccountName,
			Prompt:       item.Prompt,
			Status:       tasks.Status(item.Status),
			Results:      splitLines(item.Outputs),
			Error:        item.Error,
			Elapsed:      time.Duration(item.ElapsedMS) * time.Millisecond,
			Undispatched: item.Undispatched,
			QualityNote:  item.QualityNote,
		}
		// A stored row has no live submission context after restart.
		switch t.Status {
		case tasks.StatusSuccess, tasks.StatusFailed, tasks.StatusSkipped, tasks.StatusNeedsUser, tasks.StatusNeedsReview:
		default:
			prior := t.Status
			t.InterruptedFrom = &prior
			t.Status = tasks.StatusNeedsReview
		}
		if item.Source != "" {
			t.Images = []string{item.Source}
		}
		out = append(out, t)
	}
	return out
}

type taskStampKey struct {
	index                                     int
	platform, prompt, status, source, outputs string
}

func recordIndex(index, position int) int {
	if index > 0 {
		return index
	}
	return position + 1
}

func stampKey(index int, r store.SessionTask) taskStampKey {
	return taskStampKey{index: index, platform: r.Platform, prompt: r.Prompt, status: r.Status, source: r.Source, outputs: r.Outputs}
}

func (a *App) setWorkspaceStamps(slot workspaceSlot, saved map[taskStampKey]int64) {
	if len(saved) == 0 {
		delete(a.stamps, slot)
		return
	}
	if a.stamps == nil {
		a.stamps = make(map[workspaceSlot]map[taskStampKey]int64)
	}
	a.stamps[slot] = saved
}

func (a *App) rememberStamps(slot workspaceSlot, items []store.SessionTask, queue []tasks.Task) {
	saved := make(map[taskStampKey]int64, len(items))
	for i, record := range items {
		// Restored rows get indexes in SQLite order. Live indexes survive deletion of an earlier row.
		index := i + 1
		if queue != nil {
			index = recordIndex(queue[i].Index, i)
		}
		saved[stampKey(index, record)] = record.At
	}
	a.setWorkspaceStamps(slot, saved)
}
