package ui

import (
	"fmt"
	"hash/maphash"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/prompts"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

func emptyWorkbenchState() WorkbenchStateDTO {
	return WorkbenchStateDTO{
		Platform:          "豆包",
		Platforms:         []string{},
		EnabledProviders:  map[string]bool{},
		PromptOptions:     []string{},
		PromptTemplates:   []PromptOptionDTO{},
		WashStyleOptions:  []string{},
		OutputPresets:     []string{},
		OutputRatios:      []string{},
		OutputResolutions: []string{},
		OutputCapsSource:  "default",
		Sources:           []SourceItemDTO{},
		PlanMissing:       []string{},
		ActiveRows:        []ResultRowDTO{},
		IssueRows:         []ResultRowDTO{},
		PendingTiles:      []ResultTileDTO{},
		DoneTiles:         []ResultTileDTO{},
		Lanes:             []AccountLaneDTO{},
		ConcurrencyMax:    tasks.PlatformInFlight,
		GalleryItems:      []SourceItemDTO{},
		RepeatCount:       1,
		FissionCount:      prompts.DefaultFissionCount,
		ImagePromptMode:   "unified",
	}
}

func (a *App) buildWorkbenchStartLabel(canStart bool, plannedTasks int) string {
	switch {
	case a.mcpRunning():
		return "停止 MCP 任务"
	case a.running:
		return "停止任务"
	case a.washing():
		return "开始洗图"
	case a.fissioning():
		return "开始裂变"
	case a.batchMode == batchImage:
		if canStart && plannedTasks > 0 {
			return fmt.Sprintf("开始图生图 (%d)", plannedTasks)
		}
		return "开始图生图"
	default:
		if canStart && plannedTasks > 0 {
			return fmt.Sprintf("开始文生图 (%d)", plannedTasks)
		}
		return "开始文生图"
	}
}

func (a *App) buildAccountLaneDTOs(accounts []store.Browser, now time.Time, mediaURLCached func(string) string) []AccountLaneDTO {
	board := a.accountBoard(accounts)
	rowByID := make(map[int64]store.Browser, len(accounts))
	for _, b := range accounts {
		if a.manager != nil {
			b.IsRunning = a.manager.IsRunning(b.ID)
		}
		rowByID[b.ID] = b
	}
	lanes := make([]AccountLaneDTO, 0, len(board.Lanes))
	for _, ln := range board.Lanes {
		row := rowByID[ln.ID]
		op, pending := a.browserPending[ln.ID]
		pendingOp := ""
		if pending {
			pendingOp = op.opKind()
		}
		quotaView := buildAccountQuotaView(row, ln.Cap, now)
		dto := AccountLaneDTO{
			ID:                 ln.ID,
			Platform:           ln.Platform,
			Title:              laneAccountTitle(ln),
			State:              string(ln.State),
			Action:             ln.Action,
			UsedToday:          ln.UsedToday,
			SuccessToday:       ln.SuccessToday,
			FailedToday:        ln.FailedToday,
			Cap:                ln.Cap,
			CoolUntil:          ln.CoolUntil,
			UsagePct:           quotaView.UsagePct,
			UsageLabel:         quotaView.UsageLabel,
			Disabled:           ln.Disabled || row.Disabled,
			IsRunning:          row.IsRunning,
			IsLoggedIn:         row.IsLoggedIn,
			Pending:            pending,
			PendingOp:          pendingOp,
			Engine:             row.Engine,
			LastError:          row.LastError,
			CreditsSynced:      quotaView.CreditsSynced,
			CreditsRemain:      quotaView.CreditsRemain,
			CreditsTotal:       quotaView.CreditsTotal,
			CreditCost:         quotaView.CreditCost,
			CreditsResetAt:     quotaView.CreditsResetAt,
			CreditsResetLabel:  quotaView.CreditsResetLabel,
			CreditsCycle:       quotaView.CreditsCycle,
			CreditsCycleLabel:  quotaView.CreditsCycleLabel,
			MemberTier:         quotaView.MemberTier,
			MemberLabel:        quotaView.MemberLabel,
			ConcurrencyLimit:   quotaView.ConcurrencyLimit,
			ConcurrencyLabel:   quotaView.ConcurrencyLabel,
			WatermarkFree:      quotaView.WatermarkFree,
			UsagePercent:       quotaView.UsagePercent,
			PlatformLimited:    quotaView.PlatformLimited,
			LimitTips:          quotaView.LimitTips,
			ResetCardCount:     quotaView.ResetCardCount,
			CreditsSyncedAt:    quotaView.CreditsSyncedAt,
			CreditsSyncedLabel: quotaView.CreditsSyncedLabel,
		}
		if row.Expired(now) {
			dto.LastError = ""
		}
		if ln.NextReadyAt.After(now) {
			dto.ReadyInSec = int(ln.NextReadyAt.Sub(now).Seconds()) + 1
		}
		if ln.CoolUntil > now.Unix() {
			dto.CooldownAt = time.Unix(ln.CoolUntil, 0).Local().Format("15:04")
		}
		if ln.Job != nil {
			dto.HasJob = true
			index := ln.Job.Index
			if len(a.retryBase) > 0 && ln.Job.RetryOf > 0 {
				index = ln.Job.RetryOf
			}
			dto.Job = LaneJobDTO{
				TaskIndex: index,
				Prompt:    ln.Job.Prompt,
				SourceURL: mediaURLCached(ln.Job.Image),
				Status:    string(ln.State),
				Elapsed:   formatElapsedDuration(now.Sub(ln.Job.Started), false),
			}
		}
		lanes = append(lanes, dto)
	}
	return lanes
}

// Result actions are valid for the displayed workspace and task contents during this process.
var resultActionSeed = maphash.MakeSeed()

func (a *App) resultActionScope() string {
	platform, page := a.selectedPlatform(), a.statePage
	return fmt.Sprintf("%s/%d/%d", workspacePageKeyFor(platform, page), a.sessionIDFor(platform, page), a.resultRunSerial)
}

func taskActionKey(scope string, t tasks.Task) string {
	target := struct {
		Scope, Platform, Prompt, Error, Inputs, Outputs, Quality string
		Index                                                    int
		Account                                                  int64
		Status                                                   tasks.Status
		Started                                                  time.Time
		Elapsed                                                  time.Duration
		Interrupted, Undispatched                                bool
	}{
		Scope: scope, Platform: t.Platform, Prompt: t.Prompt, Error: t.Error,
		Inputs: strings.Join(t.Images, "\x00"), Outputs: strings.Join(t.Results, "\x00"), Quality: t.QualityNote,
		Index: t.Index, Account: t.BrowserID, Status: t.Status, Started: t.StartedAt, Elapsed: t.Elapsed,
		Interrupted: t.InterruptedFrom != nil, Undispatched: t.Undispatched,
	}
	return strconv.FormatUint(maphash.Comparable(resultActionSeed, target), 36)
}

func batchRetryKey(scope string, items []tasks.Task) string {
	var h maphash.Hash
	h.SetSeed(resultActionSeed)
	found := false
	for _, t := range items {
		if t.CanRetryInBatch() {
			h.WriteString(taskActionKey(scope, t))
			h.WriteByte(0)
			found = true
		}
	}
	if !found {
		return ""
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

func (a *App) buildWorkbenchState() WorkbenchStateDTO {
	if a == nil {
		return emptyWorkbenchState()
	}
	a.syncPage()
	mode := "free"
	switch a.statePage {
	case pageWash:
		mode = "wash"
	case pageFission:
		mode = "fission"
	}
	items := a.workspaceQueue(a.selectedPlatform(), a.statePage)
	tally := TallyTasks(items)
	accounts := a.configuredBrowsers()
	activeRows, issueRows, doneTiles, doneTasks := a.classifyResultRowsWithBrowsers(items, 4, accounts)
	acctTitleByID := make(map[int64]string, len(accounts))
	acctEngineByID := make(map[int64]string, len(accounts))
	for _, b := range accounts {
		acctTitleByID[b.ID] = accountLabel(b)
		if eng := strings.TrimSpace(b.Engine); eng != "" {
			acctEngineByID[b.ID] = eng
		} else {
			acctEngineByID[b.ID] = browser.KindFingerprint
		}
	}

	now := time.Now()
	urlCache := make(map[string]string, 32)
	mediaURLCached := func(p string) string {
		if p == "" {
			return ""
		}
		if u, ok := urlCache[p]; ok {
			return u
		}
		u := a.mediaURL(p)
		urlCache[p] = u
		return u
	}

	scope := a.resultActionScope()
	mapTile := func(t resultTile) ResultTileDTO {
		reason, act := tileFailure(t.task)
		var actionKey string
		if act != "" && !a.running {
			actionKey = taskActionKey(scope, t.task)
		}
		src := taskSource(t.task)
		acctName := strings.TrimSpace(t.task.AccountName)
		if acctName == "" && t.task.BrowserID > 0 {
			acctName = acctTitleByID[t.task.BrowserID]
		}
		engine := acctEngineByID[t.task.BrowserID]
		if engine == "" {
			engine = browser.KindFingerprint
		}
		rewashCount := 0
		if a.statePage == pageWash && src != "" && a.rewashCounts != nil {
			rewashCount = a.rewashCounts[filepath.Clean(src)]
		}
		phase := ""
		if isTaskActiveStatus(t.task.Status) {
			phase = string(t.task.Phase)
		}
		return ResultTileDTO{
			Key:         t.key,
			TaskIndex:   t.task.Index,
			Title:       tileTitle(t),
			Status:      tileStatus(t.task),
			Phase:       phase,
			Path:        t.path,
			FileURL:     mediaURLCached(t.path),
			SrcURL:      mediaURLCached(src),
			Platform:    t.task.Platform,
			AccountID:   t.task.BrowserID,
			AccountName: acctName,
			Engine:      engine,
			Elapsed:     taskElapsedText(t.task, now),
			Prompt:      t.task.Prompt,
			Rewritten:   t.task.Rewritten,
			Reason:      reason,
			QualityNote: t.task.QualityNote,
			ActionText:  act,
			ActionKey:   actionKey,
			CanReplace:  !a.running && src != "" && t.task.Status != tasks.StatusRunning,
			CanRewash:   a.statePage == pageWash && !a.running && t.task.Status == tasks.StatusSuccess && (src != "" || t.path != ""),
			RewashCount: rewashCount,
		}
	}
	mapRows := func(in []resultRow) []ResultRowDTO {
		out := make([]ResultRowDTO, 0, len(in))
		for _, r := range in {
			tiles := make([]ResultTileDTO, 0, len(r.tiles))
			for _, t := range r.tiles {
				tiles = append(tiles, mapTile(t))
			}
			out = append(out, ResultRowDTO{
				Key:     r.key,
				Header:  r.header,
				Issue:   r.issue,
				Title:   r.title,
				Summary: r.summary,
				Tiles:   tiles,
			})
		}
		return out
	}
	mappedDone := make([]ResultTileDTO, 0, len(doneTiles))
	for _, t := range doneTiles {
		mappedDone = append(mappedDone, mapTile(t))
	}
	pendingTiles := make([]ResultTileDTO, 0)
	for pos, task := range items {
		if task.Status == tasks.StatusPending || task.Status == "" {
			pendingTiles = append(pendingTiles, mapTile(resultTile{
				key:  fmt.Sprintf("q-%d-%d", task.Index, pos),
				task: task,
			}))
		}
	}

	srcLimit := min(len(a.sources), 24)
	srcs := make([]SourceItemDTO, 0, srcLimit)
	for i := 0; i < srcLimit; i++ {
		s := a.sources[i]
		srcs = append(srcs, SourceItemDTO{
			Index:      i,
			Path:       s.Path,
			Name:       filepath.Base(s.Path),
			FileURL:    mediaURLCached(s.Path),
			Washed:     s.Washed,
			Washing:    s.Washing,
			WashOutput: s.WashOutput,
			OutputURL:  mediaURLCached(s.WashOutput),
			Selected:   i == a.srcSel,
		})
	}
	washedCount := 0
	for _, s := range a.sources {
		if s.Washed {
			washedCount++
		}
	}

	kind := a.workbenchModeKind()
	curChoice := a.currentModePromptChoice()
	selectable, promptTemplates := workbenchPromptItems(kind, a.userPrompts)
	opts := workspacePromptOptions(kind, a.userPrompts)
	optLabels := promptLabels(opts)
	if optLabels == nil {
		optLabels = []string{}
	}
	if curChoice == "" || (curChoice != choosePromptLabel && promptOptionID(curChoice, selectable) == "") {
		curChoice = choosePromptLabel
	}

	selectedPlatform := a.selectedPlatform()
	outputCaps := a.outputCapsFor(selectedPlatform)
	outputPrefs := a.outputPrefsFor(selectedPlatform)
	presetLabels := outputPresetLabelsForCaps(outputCaps)
	outputRatios := append([]string{}, outputCaps.Ratios...)
	if outputRatios == nil {
		outputRatios = []string{}
	}
	outputResolutions := append([]string{}, outputCaps.Resolutions...)
	if outputResolutions == nil {
		outputResolutions = []string{}
	}
	outputCapsSource := outputCaps.Source
	if outputCapsSource == "" {
		outputCapsSource = "default"
	}
	outputCapsSyncedLabel := ""
	if outputCaps.SyncedAt > 0 {
		outputCapsSyncedLabel = formatSyncedAtLabel(outputCaps.SyncedAt, now)
	}
	outputCapsSyncing := a.outputCapsSyncing != nil && a.outputCapsSyncing[selectedPlatform]

	plan := a.workbenchPlan(accounts)
	readError := a.workspaceReadError(selectedPlatform, a.statePage)
	var retryKey string
	if readError == "" && !a.running {
		retryKey = batchRetryKey(scope, items)
	}
	canStart := readError == "" && !a.renameUpdateActive() && len(a.browserPending) == 0 && plan.Action == StartGenerate
	_, plannedTasks := a.plannedTaskCount()
	promptUnitCount := len(a.taskPromptList())
	templateLocked := a.statePage == pageHome && a.batchMode == batchText && strings.TrimSpace(a.promptPick) != "" && strings.Contains(strings.TrimSpace(a.prompts), "\n")
	startLabel := a.buildWorkbenchStartLabel(canStart, plannedTasks)
	lanes := a.buildAccountLaneDTOs(accounts, now, mediaURLCached)

	galleryItems := make([]SourceItemDTO, 0)
	gallerySelCount := 0
	if a.galleryOn {
		galleryItems = make([]SourceItemDTO, 0, len(a.sources))
		for i, s := range a.sources {
			sel := a.gallerySelected != nil && a.gallerySelected[s.Path]
			if sel {
				gallerySelCount++
			}
			galleryItems = append(galleryItems, SourceItemDTO{
				Index:    i,
				Path:     s.Path,
				Name:     filepath.Base(s.Path),
				FileURL:  mediaURLCached(s.Path),
				Washed:   s.Washed,
				Washing:  s.Washing,
				Selected: sel,
			})
		}
	}

	parts := a.currentPromptParts()
	structuredCount := 0
	for _, r := range parts.rows() {
		if r.part.Enabled {
			structuredCount++
		}
	}

	planMissing := a.missingBrowserNames(accounts)
	if planMissing == nil {
		planMissing = []string{}
	}
	planPlatforms := plan.Platforms
	if planPlatforms == nil {
		planPlatforms = []string{}
	}

	rewashUndoCount := 0
	canUndoRewash := a.statePage == pageWash && !a.running && a.rewashUndo != nil && a.rewashUndo.page == pageWash && a.rewashUndo.count > 0
	if canUndoRewash {
		rewashUndoCount = a.rewashUndo.count
	}

	allProviders := provider.All()
	enabledProviders := make(map[string]bool, len(allProviders))
	for _, spec := range allProviders {
		enabledProviders[string(spec.ID)] = a.stageEnabled(spec.Name)
	}

	return WorkbenchStateDTO{
		Mode:                  mode,
		Page:                  a.statePage,
		BatchMode:             a.batchMode,
		Platform:              selectedPlatform,
		Platforms:             planPlatforms,
		EnabledProviders:      enabledProviders,
		Prompts:               a.prompts,
		PromptChoice:          curChoice,
		PromptOptions:         optLabels,
		PromptTemplates:       promptTemplates,
		PromptSuffix:          a.promptSuffix,
		UseSuffix:             a.useSuffix,
		WashStyle:             a.washStyle,
		WashStyleOptions:      washStyleLabels(),
		OutputPreset:          outputPrefs.preset,
		OutputPresets:         presetLabels,
		OutputMode:            outputPrefs.mode,
		OutputRatio:           outputPrefs.ratio,
		OutputRatios:          outputRatios,
		OutputResolution:      outputPrefs.resolution,
		OutputResolutions:     outputResolutions,
		OutputCapsSource:      outputCapsSource,
		OutputCapsSyncedAt:    outputCaps.SyncedAt,
		OutputCapsSyncedLabel: outputCapsSyncedLabel,
		OutputCapsModel:       outputCaps.Model,
		OutputCapsSyncing:     outputCapsSyncing,
		OutputAutoLabel:       outputCaps.AutoLabel,
		OutputSupportsAuto:    outputCaps.SupportsAuto,
		Sources:               srcs,
		SourcesTotal:          len(a.sources),
		WashedCount:           washedCount,
		SelectedSource:        a.srcSel,
		SkipImages:            a.skipImages,
		Running:               a.running,
		RunPage:               a.runPage,
		Progress:              a.progress,
		ProgText:              a.progText,
		CanStart:              canStart,
		StartLabel:            startLabel,
		PlanMissing:           planMissing,
		OutputNote:            a.outputNote,
		ActiveRows:            mapRows(activeRows),
		IssueRows:             mapRows(issueRows),
		PendingTiles:          pendingTiles,
		DoneTiles:             mappedDone,
		PendingCount:          len(pendingTiles),
		DoneCount:             len(mappedDone),
		DoneTasks:             doneTasks,
		WorkspaceReadError:    readError,
		BatchRetryKey:         retryKey,
		FailedCount:           tally.Failed,
		NeedsCount:            tally.Needs,
		ActiveCount:           tally.Running,
		TotalCount:            len(items),
		ResultsDoneOpen:       a.resultsDoneOpen,
		StageTab:              a.stageTab,
		Lanes:                 lanes,
		LaneCollapsed:         a.laneCollapsed,
		ConcurrencyAuto:       a.concurrencyAutoFor(selectedPlatform),
		ConcurrencyMax:        a.concurrencyMaxFor(selectedPlatform),
		PreviewOn:             a.previewOn,
		PreviewPath:           a.previewPath,
		PreviewURL:            mediaURLCached(a.previewPath),
		GalleryOn:             a.galleryOn,
		GallerySelected:       gallerySelCount,
		GalleryAll:            len(a.sources) > 0 && gallerySelCount == len(a.sources),
		GalleryItems:          galleryItems,
		StructuredOpen:        a.structuredOpen,
		StructuredCount:       structuredCount,
		CanUndoRewash:         canUndoRewash,
		RewashUndoCount:       rewashUndoCount,
		RepeatCount:           a.currentRepeatCount(),
		FissionCount:          prompts.ClampFissionCount(a.fissionCount),
		FissionKeepStyle:      a.fissionKeepStyle,
		ImagePromptMode:       normalizeImagePromptMode(a.imagePromptMode),
		PlannedTasks:          plannedTasks,
		PromptUnitCount:       promptUnitCount,
		TemplateLocked:        templateLocked,
	}
}

func cloneTasksForSnapshot(in []tasks.Task) []tasks.Task {
	out := make([]tasks.Task, len(in))
	for i, t := range in {
		t.Images = append([]string(nil), t.Images...)
		t.Results = append([]string(nil), t.Results...)
		out[i] = t
	}
	return out
}

func trashFolderLabel() string {
	if runtime.GOOS == "darwin" {
		return "废纸篓"
	}
	return "回收站"
}

func findQueueResultTarget(queue []tasks.Task, taskIndex int, path string) (queueIdx int, resultIdx int, verifiedPath string) {
	wantPath := strings.TrimSpace(path)
	cleanWant := ""
	if wantPath != "" {
		cleanWant = filepath.Clean(wantPath)
	}
	for qi, t := range queue {
		if t.Index != taskIndex {
			continue
		}
		if cleanWant == "" {
			if len(t.Results) == 1 {
				if r := strings.TrimSpace(t.Results[0]); r != "" {
					return qi, 0, r
				}
			}
			return qi, -1, ""
		}
		for ri, raw := range t.Results {
			if r := strings.TrimSpace(raw); r != "" && filepath.Clean(r) == cleanWant {
				return qi, ri, r
			}
		}
	}
	if cleanWant != "" {
		for qi, t := range queue {
			for ri, raw := range t.Results {
				if r := strings.TrimSpace(raw); r != "" && filepath.Clean(r) == cleanWant {
					return qi, ri, r
				}
			}
		}
	}
	return -1, -1, ""
}
