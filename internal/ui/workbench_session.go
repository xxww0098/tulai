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
	base := workspacePageKey(page)
	if spec, ok := provider.ByName(platform); ok {
		return spec.SessionPagePrefix() + base
	}
	return provider.MustByID(provider.Doubao).SessionPagePrefix() + base
}

func (a *App) sessionID(page int) int64 {
	return a.sessionIDFor(a.selectedPlatform(), page)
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

func (a *App) setSessionID(page int, id int64) {
	a.setSessionIDFor(a.selectedPlatform(), page, id)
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

func (a *App) persistWorkspaceFor(platform string, page int) bool {
	if a == nil || a.store == nil {
		return false
	}
	if a.persistDeferral > 0 {
		if a.dirtyWorkspace == nil {
			a.dirtyWorkspace = map[workspaceSlot]struct{}{}
		}
		a.dirtyWorkspace[workspaceSlot{platform: platform, page: page}] = struct{}{}
		return true
	}
	return a.writeWorkspaceFor(platform, page)
}

func (a *App) writeDirtyWorkspaces() {
	if a == nil || a.store == nil || len(a.dirtyWorkspace) == 0 {
		return
	}
	slots := make([]workspaceSlot, 0, len(a.dirtyWorkspace))
	for sl := range a.dirtyWorkspace {
		slots = append(slots, sl)
	}
	clear(a.dirtyWorkspace)
	for _, sl := range slots {
		a.writeWorkspaceFor(sl.platform, sl.page)
	}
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

func (a *App) writeWorkspace(page int) bool {
	return a.writeWorkspaceFor(a.selectedPlatform(), page)
}

func (a *App) writeWorkspaceFor(platform string, page int) bool {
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
	items := a.tasksForSession(page, a.tasksToSaveFor(platform, page))
	id, err := a.store.SaveActive(sess, items)
	if err != nil {
		logging.Log.Warning("保存工作区失败: %v", err)
		return false
	}
	a.setSessionIDFor(platform, page, id)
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

func (a *App) restoreWorkspace(page int) {
	a.restoreWorkspaceFor(a.selectedPlatform(), page)
}

func (a *App) restoreWorkspaceFor(platform string, page int) {
	if a == nil || a.store == nil {
		return
	}
	sess, items, ok, err := a.store.ActiveSession(workspacePageKeyFor(platform, page))
	if err != nil || !ok {
		return
	}
	a.applySessionFor(platform, page, sess, items)
}

func (a *App) applySession(page int, sess store.Session, items []store.SessionTask) {
	a.applySessionFor(a.selectedPlatform(), page, sess, items)
}

func (a *App) applySessionFor(platform string, page int, sess store.Session, items []store.SessionTask) {
	a.setSessionIDFor(platform, page, sess.ID)
	if page == pageWash {
		a.onWorkspace(platform, page, func() { a.applyWashSession(sess, items) })
		return
	}
	q := queueFromSession(items)
	a.onWorkspace(platform, page, func() {
		a.prompts = sess.Prompts
		if page == pageFission {
			a.fissionPromptChoice = choosePromptLabel
			if !a.skipImages && strings.TrimSpace(a.prompts) == "" {
				a.prompts = DefaultFissionPrompt
			}
		}
		if len(sess.Sources) > 0 {
			a.sources = make([]sourceImage, 0, len(sess.Sources))
			for _, src := range sess.Sources {
				if page == pageHome {
					if hash, ok := hashImageFile(src.Path); ok {
						a.sources = append(a.sources, sourceImage{Path: src.Path, Hash: hash})
						continue
					}
				}
				a.sources = append(a.sources, sourceImage{Path: src.Path})
			}
		}
		a.srcSel = -1
		a.queue = q
		a.progress = sess.Progress
		a.progText = sess.ProgText
	})
}

func (a *App) applyWashSession(sess store.Session, items []store.SessionTask) {
	a.prompts = sess.Prompts
	if strings.TrimSpace(a.prompts) == "" {
		a.prompts = a.defaultWashPrompt()
	}
	a.washPromptChoice = choosePromptLabel
	if len(sess.Sources) > 0 {
		a.sources = make([]sourceImage, 0, len(sess.Sources))
		for _, src := range sess.Sources {
			a.sources = append(a.sources, sourceImage{
				Path:       src.Path,
				Washed:     src.Washed,
				WashOutput: src.Output,
			})
		}
	}
	a.srcSel = -1
	a.queue = queueFromSession(items)
	a.applyWashQueue(a.queue)
	a.progress = sess.Progress
	a.progText = sess.ProgText
}

func (a *App) tasksToSave(page int) []tasks.Task {
	return a.tasksToSaveFor(a.selectedPlatform(), page)
}

func (a *App) tasksToSaveFor(platform string, page int) []tasks.Task {
	if a.running && a.runPage == page && (a.runPlatform == "" || a.runPlatform == platform) && a.engine != nil {
		if view := a.engine.View(); view != nil {
			items := view.Snapshot()
			if page == pageFission && len(a.fissionRetryBase) > 0 {
				return mergeFissionRetry(a.fissionRetryBase, items)
			}
			return items
		}
	}
	return a.stateOfFor(platform, page).queue
}

func (a *App) tasksForSession(page int, items []tasks.Task) []store.SessionTask {
	out := make([]store.SessionTask, 0, len(items))
	for ord, t := range items {
		outputs := joinPaths(t.Results)
		source := taskSource(t)
		key := stampKey(page, ord, string(t.Status), source, outputs)
		finishedAt := a.stampAt(key)
		acct := a.sessionAccountName(t)
		out = append(out, store.SessionTask{
			Ord:          ord,
			Platform:     t.Platform,
			AccountID:    t.BrowserID,
			AccountName:  acct,
			Prompt:       t.Prompt,
			Source:       source,
			Status:       string(t.Status),
			Outputs:      outputs,
			Error:        t.Error,
			ElapsedMS:    t.Elapsed.Milliseconds(),
			At:           finishedAt,
			Undispatched: t.Undispatched,
			QualityNote:  t.QualityNote,
		})
	}
	a.rememberStamps(page, out)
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
		if item.Source != "" {
			t.Images = []string{item.Source}
		}
		out = append(out, t)
	}
	return out
}

func stampKey(page, ord int, status, source, outputs string) string {
	return fmt.Sprintf("%d:%d:%s:%s:%s", page, ord, status, source, outputs)
}

func (a *App) stampAt(key string) int64 {
	if a.stamps != nil {
		if ts, ok := a.stamps[key]; ok {
			return ts
		}
	}
	return time.Now().Unix()
}

func (a *App) rememberStamps(page int, items []store.SessionTask) {
	if a.stamps == nil {
		a.stamps = map[string]int64{}
	}
	for _, it := range items {
		key := stampKey(page, it.Ord, it.Status, it.Source, it.Outputs)
		a.stamps[key] = it.At
	}
}
