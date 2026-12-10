package ui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/captcha"
	"github.com/xxww0098/tulai/internal/images"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/prompts"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

const (
	DefaultWashPrompt    = prompts.DefaultWashPrompt
	DefaultFissionPrompt = prompts.DefaultFissionPrompt
	verificationHint     = "在浏览器中完成验证后重新开始任务"
)

func parseIntDefault(s string, def int) int {
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n); err == nil {
		return n
	}
	return def
}

func (a *App) removeWorkbenchSourceInternal(idx int) {
	if a == nil || a.running {
		return
	}
	if idx >= 0 && idx < len(a.sources) {
		a.sources = append(a.sources[:idx], a.sources[idx+1:]...)
		if a.srcSel == idx {
			a.srcSel = -1
		} else if a.srcSel > idx {
			a.srcSel--
		}
		a.persistWorkspace(a.statePage)
		a.emit("workbench")
	}
}

// ---- Page switching & session management ----

func platformSettingKey(platform, base string) string {
	if spec, ok := provider.ByName(platform); ok {
		return base + "_" + spec.WorkspaceKeySuffix()
	}
	return base + "_" + string(provider.Doubao)
}

func defaultWashPromptFor(platform string) string {
	if platform == provider.NameQwenIntl {
		return prompts.QwenIntlWashPrompt
	}
	if platform == provider.NameJimeng {
		return prompts.JimengWashPrompt
	}
	if platform == provider.NameDoubao {
		return prompts.DoubaoWashPrompt
	}
	return DefaultWashPrompt
}

func defaultPageStateFor(platform string, page int) pageState {
	st := pageState{srcSel: -1}
	if page == pageWash {
		st.prompts = defaultWashPromptFor(platform)
	} else if page == pageFission {
		st.prompts = DefaultFissionPrompt
	}
	return st
}

func defaultPlatformWorkspace(platform string) platformWorkspace {
	return platformWorkspace{
		pages: map[int]pageState{
			pageHome:    defaultPageStateFor(platform, pageHome),
			pageWash:    defaultPageStateFor(platform, pageWash),
			pageFission: defaultPageStateFor(platform, pageFission),
		},
		batchMode:           batchText,
		genPromptChoice:     choosePromptLabel,
		imgGenPromptChoice:  choosePromptLabel,
		washPromptChoice:    choosePromptLabel,
		fissionPromptChoice: choosePromptLabel,
		textRepeat:          1,
		imageRepeat:         1,
		fissionCount:        prompts.DefaultFissionCount,
		imagePromptMode:     "unified",
	}
}

func workspacePageState(ws platformWorkspace, platform string, page int) pageState {
	if st, ok := ws.pages[page]; ok {
		return st
	}
	return defaultPageStateFor(platform, page)
}

func (a *App) capturePage() pageState {
	return pageState{
		sources: a.sources, srcSel: a.srcSel, prompts: a.prompts, queue: a.queue,
		progress: a.progress, progText: a.progText, stageTab: a.stageTab, stagePicked: a.stagePicked,
		skipImages: a.skipImages,
	}
}

func (a *App) restorePage(s pageState) {
	a.sources, a.srcSel, a.prompts, a.queue = s.sources, s.srcSel, s.prompts, s.queue
	a.progress, a.progText, a.stageTab, a.stagePicked = s.progress, s.progText, s.stageTab, s.stagePicked
	a.skipImages = s.skipImages
}

func (a *App) capturePlatformWorkspace() platformWorkspace {
	pages := make(map[int]pageState, len(a.parked)+1)
	for p, st := range a.parked {
		pages[p] = st
	}
	pages[a.statePage] = a.capturePage()
	return platformWorkspace{
		pages:               pages,
		batchMode:           a.batchMode,
		textPrompts:         a.resolvedTextPrompts(),
		imgPrompts:          a.resolvedImagePrompts(),
		freeformPrompts:     a.freeformPrompts,
		imgFreeformPrompts:  a.imgFreeformPrompts,
		promptPick:          a.promptPick,
		imgPromptPick:       a.imgPromptPick,
		promptChoice:        a.promptChoice,
		genPromptChoice:     a.genPromptChoice,
		imgGenPromptChoice:  a.imgGenPromptChoice,
		washPromptChoice:    a.washPromptChoice,
		fissionPromptChoice: a.fissionPromptChoice,
		textRepeat:          clampRepeat(a.textRepeat),
		imageRepeat:         clampRepeat(a.imageRepeat),
		fissionCount:        prompts.ClampFissionCount(a.fissionCount),
		fissionKeepStyle:    a.fissionKeepStyle,
		imagePromptMode:     normalizeImagePromptMode(a.imagePromptMode),
		genSession:          a.genSession,
		washSession:         a.washSession,
		fissionSession:      a.fissionSession,
		rewashCounts:        a.rewashCounts,
		rewashUndo:          a.rewashUndo,
		resultsDoneOpen:     a.resultsDoneOpen,
		gallerySelected:     a.gallerySelected,
		retryBase:           a.retryBase,
	}
}

func (a *App) restorePlatformWorkspace(ws platformWorkspace, platform string) {
	parked := make(map[int]pageState, len(ws.pages))
	for p, st := range ws.pages {
		if p != a.statePage {
			parked[p] = st
		}
	}
	a.parked = parked
	a.restorePage(workspacePageState(ws, platform, a.statePage))
	a.batchMode = ws.batchMode
	a.textPrompts = ws.textPrompts
	a.imgPrompts = ws.imgPrompts
	a.freeformPrompts = ws.freeformPrompts
	a.imgFreeformPrompts = ws.imgFreeformPrompts
	a.promptPick = ws.promptPick
	a.imgPromptPick = ws.imgPromptPick
	a.promptChoice = ws.promptChoice
	a.genPromptChoice = ws.genPromptChoice
	a.imgGenPromptChoice = ws.imgGenPromptChoice
	a.washPromptChoice = ws.washPromptChoice
	a.fissionPromptChoice = ws.fissionPromptChoice
	a.textRepeat = clampRepeat(ws.textRepeat)
	a.imageRepeat = clampRepeat(ws.imageRepeat)
	a.fissionCount = prompts.ClampFissionCount(ws.fissionCount)
	a.fissionKeepStyle = ws.fissionKeepStyle
	a.imagePromptMode = normalizeImagePromptMode(ws.imagePromptMode)
	a.genSession = ws.genSession
	a.washSession = ws.washSession
	a.fissionSession = ws.fissionSession
	a.rewashCounts = ws.rewashCounts
	a.rewashUndo = ws.rewashUndo
	a.resultsDoneOpen = ws.resultsDoneOpen
	a.gallerySelected = ws.gallerySelected
	a.retryBase = ws.retryBase
}

func clampRepeat(n int) int {
	if n < 1 {
		return 1
	}
	if n > 10 {
		return 10
	}
	return n
}

func normalizeImagePromptMode(mode string) string {
	if strings.TrimSpace(mode) == "per_line" {
		return "per_line"
	}
	return "unified"
}

func (a *App) homePrompts() string {
	if a.statePage == pageHome {
		return a.prompts
	}
	if gen, ok := a.parked[pageHome]; ok {
		return gen.prompts
	}
	return ""
}

func (a *App) setHomePrompts(v string) {
	if a.statePage == pageHome {
		a.prompts = v
		return
	}
	if a.parked == nil {
		a.parked = map[int]pageState{}
	}
	gen, ok := a.parked[pageHome]
	if !ok {
		gen = defaultPageStateFor(a.selectedPlatform(), pageHome)
	}
	gen.prompts = v
	a.parked[pageHome] = gen
}

func (a *App) resolvedTextPrompts() string {
	if a.batchMode == batchText {
		return a.homePrompts()
	}
	return a.textPrompts
}

func (a *App) resolvedImagePrompts() string {
	if a.batchMode == batchImage {
		return a.homePrompts()
	}
	return a.imgPrompts
}

func (a *App) switchBatchMode(next int, carryIfEmpty bool) bool {
	if next != batchImage {
		next = batchText
	}
	if a.batchMode == next {
		return false
	}
	cur := a.homePrompts()
	if a.batchMode == batchText {
		a.textPrompts = cur
		if carryIfEmpty && strings.TrimSpace(a.imgPrompts) == "" && strings.TrimSpace(cur) != "" {
			a.imgPrompts = cur
		}
		a.batchMode = batchImage
		a.setHomePrompts(a.imgPrompts)
	} else {
		a.imgPrompts = cur
		a.batchMode = batchText
		a.setHomePrompts(a.textPrompts)
	}
	if a.store != nil {
		plat := a.selectedPlatform()
		key := platformSettingKey(plat, "batch_mode")
		if a.batchMode == batchImage {
			a.store.Set(key, "image")
		} else {
			a.store.Set(key, "text")
		}
		a.store.Set(platformSettingKey(plat, "prompts"), a.resolvedTextPrompts())
		a.store.Set(platformSettingKey(plat, "img_prompts"), a.resolvedImagePrompts())
	}
	return true
}

func (a *App) currentRepeatCount() int {
	if a.statePage != pageHome {
		return 1
	}
	if a.batchMode == batchImage {
		return clampRepeat(a.imageRepeat)
	}
	return clampRepeat(a.textRepeat)
}

func (a *App) plannedTaskCount() (units, total int) {
	switch a.statePage {
	case pageWash:
		n := len(a.washPendingPaths())
		return n, n
	case pageFission:
		n := prompts.ClampFissionCount(a.fissionCount)
		if a.skipImages {
			if len(a.taskPromptList()) == n {
				return n, n
			}
			return 0, 0
		}
		if len(a.batchImages()) == 1 {
			return n, n
		}
		return 0, 0
	default:
		repeat := a.currentRepeatCount()
		if a.batchMode == batchImage {
			n := len(a.batchImages())
			return n, n * repeat
		}
		n := len(a.taskPromptList())
		if n == 0 && strings.TrimSpace(a.promptExtras(pageHome, a.currentPromptParts())) != "" {
			n = 1
		}
		return n, n * repeat
	}
}

const maxPromptTextImportBytes = 2 << 20

func decodePromptTextBytes(data []byte) (string, error) {
	if len(data) >= 2 && ((data[0] == 0xFF && data[1] == 0xFE) || (data[0] == 0xFE && data[1] == 0xFF)) {
		decoded, err := unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder().Bytes(data)
		if err != nil || !utf8.Valid(decoded) {
			return "", fmt.Errorf("提示词文本 UTF-16 编码无效")
		}
		return string(decoded), nil
	}
	trimmed := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(trimmed) {
		return string(trimmed), nil
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil || !utf8.Valid(decoded) || bytes.Contains(decoded, []byte("\xef\xbf\xbd")) {
		return "", fmt.Errorf("提示词文本编码无效，请保存为 UTF-8 或 GBK")
	}
	return string(decoded), nil
}

func readPromptTextFiles(paths []string) (string, int, error) {
	var allLines []string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			return "", 0, fmt.Errorf("无法读取提示词文件: %w", err)
		}
		if info.IsDir() {
			return "", 0, fmt.Errorf("请选择文本文件，而不是文件夹")
		}
		if info.Size() > maxPromptTextImportBytes {
			return "", 0, fmt.Errorf("提示词文件超过 2 MB 上限")
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return "", 0, fmt.Errorf("读取提示词文件失败: %w", err)
		}
		text, err := decodePromptTextBytes(data)
		if err != nil {
			return "", 0, err
		}
		imported := prompts.ImportText(text)
		allLines = append(allLines, splitLines(imported)...)
	}
	if len(allLines) == 0 {
		return "", 0, fmt.Errorf("文件中没有可用提示词")
	}
	return strings.Join(allLines, "\n"), len(allLines), nil
}

func (a *App) applyImportedPrompts(platform, imported string, count int) {
	if a == nil || count <= 0 || strings.TrimSpace(imported) == "" || !a.canEditWorkspace(platform, pageHome) {
		return
	}
	a.onWorkspace(platform, pageHome, func() {
		if a.batchMode != batchText {
			a.switchBatchMode(batchText, false)
		}
		a.promptPick = ""
		a.promptChoice = ""
		a.genPromptChoice = choosePromptLabel
		existing := strings.TrimSpace(a.prompts)
		if existing == "" {
			a.prompts = imported
		} else {
			a.prompts = existing + "\n" + imported
		}
		a.textPrompts = a.prompts
		a.freeformPrompts = a.prompts
		if a.store != nil {
			a.store.Set(platformSettingKey(platform, "prompts"), a.textPrompts)
			a.store.Set(platformSettingKey(platform, "prompts_freeform"), a.freeformPrompts)
			a.store.Set(platformSettingKey(platform, "prompt_pick"), "")
		}
	})
	a.persistWorkspaceFor(platform, pageHome)
	a.pushToast("success", fmt.Sprintf("已导入 %d 条提示词到文生图", count))
	a.emit("workbench")
}

func (a *App) importPromptTextFiles(platform string, paths []string) error {
	imported, count, err := readPromptTextFiles(paths)
	if err != nil {
		return err
	}
	a.applyImportedPrompts(platform, imported, count)
	return nil
}

func (a *App) importPromptTextFile(platform, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return a.importPromptTextFiles(platform, []string{path})
}

func (a *App) workspaceSnapshotIfPresent(platform string) (platformWorkspace, bool) {
	if platform == a.selectedPlatform() {
		a.syncPage()
		return a.capturePlatformWorkspace(), true
	}
	ws, ok := a.platformSpaces[platform]
	return ws, ok
}

func (a *App) syncPage() {
	if !isWorkPage(a.tab) || a.statePage == a.tab {
		return
	}
	if a.parked == nil {
		a.parked = map[int]pageState{}
	}
	a.parked[a.statePage] = a.capturePage()
	next, ok := a.parked[a.tab]
	if !ok {
		next = defaultPageStateFor(a.selectedPlatform(), a.tab)
	}
	a.statePage = a.tab
	a.restorePage(next)
}

func (a *App) stateOf(page int) pageState {
	return a.stateOfFor(a.selectedPlatform(), page)
}

func (a *App) stateOfFor(platform string, page int) pageState {
	a.syncPage()
	if platform == a.selectedPlatform() {
		if page == a.statePage {
			return a.capturePage()
		}
		if s, ok := a.parked[page]; ok {
			return s
		}
		return defaultPageStateFor(platform, page)
	}
	if ws, ok := a.platformSpaces[platform]; ok {
		return workspacePageState(ws, platform, page)
	}
	return defaultPageStateFor(platform, page)
}

func (a *App) onPage(page int, fn func()) {
	if fn == nil {
		return
	}
	a.syncPage()
	if page == a.statePage {
		fn()
		return
	}
	prev := a.statePage
	if a.parked == nil {
		a.parked = map[int]pageState{}
	}
	a.parked[prev] = a.capturePage()
	cur, ok := a.parked[page]
	if !ok {
		cur = defaultPageStateFor(a.selectedPlatform(), page)
	}
	a.statePage = page
	a.restorePage(cur)
	fn()
	a.parked[page] = a.capturePage()
	a.statePage = prev
	a.restorePage(a.parked[prev])
}

func (a *App) onWorkspace(platform string, page int, fn func()) {
	if fn == nil {
		return
	}
	if platform == "" || platform == a.selectedPlatform() {
		a.onPage(page, fn)
		return
	}
	a.syncPage()
	prevPlatform := a.selectedPlatform()
	prevSpec, hasPrev := provider.ByName(prevPlatform)
	hadPrev := a.anyProviderSelected()
	if a.platformSpaces == nil {
		a.platformSpaces = map[string]platformWorkspace{}
	}
	a.platformSpaces[prevPlatform] = a.capturePlatformWorkspace()
	targetWS, ok := a.platformSpaces[platform]
	if !ok {
		targetWS = defaultPlatformWorkspace(platform)
	}
	if spec, ok := provider.ByName(platform); ok {
		a.selectOnlyProvider(spec.ID)
	} else {
		a.clearSelectedProviders()
	}
	a.restorePlatformWorkspace(targetWS, platform)
	a.onPage(page, fn)
	a.platformSpaces[platform] = a.capturePlatformWorkspace()
	if !hadPrev || !hasPrev {
		a.clearSelectedProviders()
	} else {
		a.selectOnlyProvider(prevSpec.ID)
	}
	a.restorePlatformWorkspace(a.platformSpaces[prevPlatform], prevPlatform)
}

func isWorkPage(tab int) bool {
	return tab == pageHome || tab == pageWash || tab == pageFission
}

func (a *App) washing() bool    { return a.statePage == pageWash }
func (a *App) fissioning() bool { return a.statePage == pageFission }

func pageLabel(page int) string {
	switch page {
	case pageWash:
		return "批量洗图"
	case pageFission:
		return "裂变图片"
	default:
		return "自由生图"
	}
}

func (a *App) noteWorkspacePage() {
	if a == nil {
		return
	}
	switch a.tab {
	case pageHome:
		a.workspacePage = store.PageGen
	case pageWash:
		a.workspacePage = store.PageWash
	case pageFission:
		a.workspacePage = store.PageFission
	}
}

// ---- Wash & Fission helpers ----

func (a *App) defaultWashPrompt() string {
	return defaultWashPromptFor(a.selectedPlatform())
}

func (a *App) washPrompt() string {
	p := strings.TrimSpace(a.prompts)
	if p == "" {
		return a.defaultWashPrompt()
	}
	return p
}

func (a *App) fissionPrompt() string {
	p := strings.TrimSpace(a.prompts)
	if p == "" {
		return DefaultFissionPrompt
	}
	return p
}

func (a *App) washSoloPaths() []string {
	st := a.stateOf(pageWash)
	lastModeration := make(map[string]bool, len(st.queue))
	for _, item := range st.queue {
		if len(item.Images) == 1 {
			lastModeration[filepath.Clean(item.Images[0])] = item.FailureHint().Class == tasks.FailModeration
		}
	}
	var paths []string
	for _, si := range st.sources {
		if !si.Washed && si.Path != "" && lastModeration[filepath.Clean(si.Path)] {
			paths = append(paths, si.Path)
		}
	}
	return paths
}

func (a *App) washPendingPaths() []string {
	var paths []string
	for _, si := range a.sources {
		if !si.Washed && si.Path != "" {
			paths = append(paths, si.Path)
		}
	}
	return paths
}

func (a *App) beginWashRun(paths []string, retry []tasks.Task) {
	selected := make(map[string]bool, len(paths)+len(retry))
	for _, path := range paths {
		selected[filepath.Clean(path)] = true
	}
	for _, t := range retry {
		for _, path := range t.Images {
			selected[filepath.Clean(path)] = true
		}
	}
	for i, src := range a.sources {
		a.sources[i].Washing = selected[filepath.Clean(src.Path)] && !src.Washed
	}
}

func (src *sourceImage) applyWashTask(t tasks.Task) {
	src.Washing = isTaskActiveStatus(t.Status)
	if t.Status == tasks.StatusSuccess {
		src.Washed = true
		if len(t.Results) > 0 {
			src.WashOutput = t.Results[0]
		}
	}
}

func (a *App) applyWashTask(task tasks.Task) {
	path := taskSource(task)
	if path == "" {
		return
	}
	path = filepath.Clean(path)
	for i := range a.sources {
		if filepath.Clean(a.sources[i].Path) == path {
			a.sources[i].applyWashTask(task)
		}
	}
}

func (a *App) applyWashQueue(queue []tasks.Task) {
	byPath := make(map[string]tasks.Task, len(queue))
	for _, t := range queue {
		if src := taskSource(t); src != "" {
			byPath[filepath.Clean(src)] = t
		}
	}
	for i := range a.sources {
		a.sources[i].applyWashTask(byPath[filepath.Clean(a.sources[i].Path)])
	}
}

func mergeRetryQueue(base, retry []tasks.Task) []tasks.Task {
	if len(base) == 0 {
		return retry
	}
	out := slices.Clone(base)
	positions := make(map[int]int, len(base))
	for i, task := range base {
		positions[task.Index] = i
	}
	for _, next := range retry {
		if i, ok := positions[next.RetryOf]; ok {
			next.Index, next.RetryOf = next.RetryOf, 0
			out[i] = next
		}
	}
	return out
}

func sameFissionSource(a, b string) bool {
	return filepath.Clean(strings.TrimSpace(a)) == filepath.Clean(strings.TrimSpace(b))
}

func (a *App) promptExtras(page int, parts *promptParts) string {
	extra := ""
	if parts != nil {
		extra = strings.TrimSpace(parts.text())
	}
	if page == pageWash {
		style := washStyleInstruction(a.washStyle)
		if style != "" && extra != "" {
			return extra + "\n" + style
		}
		if style != "" {
			return style
		}
	}
	return extra
}

// ---- Platform & Quota helpers ----

func (a *App) ensureProviders() map[provider.ID]*providerConfig {
	if a.providers == nil {
		a.providers = make(map[provider.ID]*providerConfig, len(provider.All()))
	}
	for _, spec := range provider.All() {
		if a.providers[spec.ID] == nil {
			a.providers[spec.ID] = &providerConfig{}
		}
	}
	return a.providers
}

func (a *App) providerCfg(id provider.ID) *providerConfig {
	if a == nil {
		return &providerConfig{}
	}
	m := a.ensureProviders()
	if cfg := m[id]; cfg != nil {
		return cfg
	}
	cfg := &providerConfig{}
	m[id] = cfg
	return cfg
}

func (a *App) providerCfgByName(platform string) *providerConfig {
	if spec, ok := provider.Lookup(platform); ok {
		return a.providerCfg(spec.ID)
	}
	return a.providerCfg(provider.Doubao)
}

func (a *App) anyProviderSelected() bool {
	if a == nil {
		return false
	}
	for _, spec := range provider.All() {
		if a.providerCfg(spec.ID).selected {
			return true
		}
	}
	return false
}

func (a *App) selectOnlyProvider(target provider.ID) {
	if a == nil {
		return
	}
	for _, spec := range provider.All() {
		a.providerCfg(spec.ID).selected = (spec.ID == target)
	}
}

func (a *App) clearSelectedProviders() {
	if a == nil {
		return
	}
	for _, spec := range provider.All() {
		a.providerCfg(spec.ID).selected = false
	}
}

func (a *App) selectedPlatform() string {
	if a == nil {
		return provider.NameDoubao
	}
	for _, spec := range provider.All() {
		if a.providerCfg(spec.ID).selected {
			return spec.Name
		}
	}
	return provider.NameDoubao
}

func (a *App) setSinglePlatform(platform string) bool {
	spec, ok := provider.ByName(platform)
	if !ok {
		return false
	}
	hadPlatform := a.anyProviderSelected()
	prevPlatform := a.selectedPlatform()
	if !hadPlatform {
		a.selectOnlyProvider(spec.ID)
		a.platformAuto = false
		return true
	}
	if prevPlatform == spec.Name {
		a.platformAuto = false
		return true
	}
	a.syncPage()
	if a.platformSpaces == nil {
		a.platformSpaces = map[string]platformWorkspace{}
	}
	a.platformSpaces[prevPlatform] = a.capturePlatformWorkspace()
	a.selectOnlyProvider(spec.ID)
	a.platformAuto = false
	a.galleryOn = false
	a.previewOn = false
	a.previewPath = ""
	nextWS, ok := a.platformSpaces[spec.Name]
	if !ok {
		nextWS = defaultPlatformWorkspace(spec.Name)
	}
	a.restorePlatformWorkspace(nextWS, spec.Name)
	return true
}

func (a *App) selectedPlatforms() []string {
	return []string{a.selectedPlatform()}
}

func (a *App) activePlatforms() []string {
	return a.selectedPlatforms()
}

func (a *App) toggleStage(platform string) {
	if a.running {
		return
	}
	a.setSinglePlatform(platform)
}

func (a *App) stageEnabled(platform string) bool {
	if a == nil {
		return false
	}
	spec, ok := provider.ByName(platform)
	if !ok {
		return false
	}
	return a.providerCfg(spec.ID).selected
}

func (a *App) shownDailyCap() int {
	return clampInt(a.providerCfg(provider.Doubao).dailyCap, 0, 200)
}

func (a *App) shownDailyCapFor(platform string) int {
	if spec, ok := provider.ByName(platform); ok {
		cfg := a.providerCfg(spec.ID)
		if cfg.dailyCapSet {
			return clampInt(cfg.dailyCap, 0, 200)
		}
	}
	return a.shownDailyCap()
}

func (a *App) dailyCaps() map[string]int {
	all := provider.All()
	out := make(map[string]int, len(all))
	for _, spec := range all {
		out[spec.Name] = a.shownDailyCapFor(spec.Name)
	}
	return out
}

func (a *App) concurrencyAutoFor(platform string) bool {
	return a.providerCfgByName(platform).concurrencyAuto
}

func (a *App) concurrencyMaxFor(platform string) int {
	raw := a.providerCfgByName(platform).concurrencyMax
	return clampInt(raw, tasks.PlatformInFlight, tasks.MaxPlatformInFlight)
}

func (a *App) taskConcurrencyFor(platform string) int {
	if !a.concurrencyAutoFor(platform) {
		return 1
	}
	if maxN := a.concurrencyMaxFor(platform); maxN > tasks.PlatformInFlight {
		return maxN
	}
	return 0
}

func (a *App) taskConcurrency() int {
	return a.taskConcurrencyFor(a.selectedPlatform())
}

// ---- Workbench task execution ----

func (a *App) workbenchPlan(rows []store.Browser) WorkbenchPlan {
	promptList := a.taskPromptList()
	var sources []string
	hasImages := false
	hasPrompts := false
	switch a.statePage {
	case pageWash:
		sources = a.washPendingPaths()
		hasImages = len(sources) > 0
	case pageFission:
		if a.skipImages {
			hasPrompts = len(promptList) == prompts.ClampFissionCount(a.fissionCount)
		} else {
			sources = a.batchImages()
			hasImages = len(sources) == 1
		}
	default:
		if a.batchMode == batchImage {
			sources = a.batchImages()
			hasImages = len(sources) > 0
		} else {
			hasPrompts = len(promptList) > 0 || strings.TrimSpace(a.promptExtras(pageHome, a.currentPromptParts())) != ""
		}
	}
	var snaps []AccountSnap
	for _, b := range rows {
		snaps = append(snaps, AccountSnap{
			Platform:  b.Platform,
			LoggedIn:  b.IsLoggedIn,
			Disabled:  b.Disabled,
			Health:    b.Health,
			CoolUntil: b.CoolUntil,
		})
	}
	all := provider.All()
	wanted := make(map[provider.ID]bool, len(all))
	for _, spec := range all {
		wanted[spec.ID] = a.stageEnabled(spec.Name)
	}
	return PlanWorkbench(WorkbenchInput{
		Running:      a.running,
		HasImages:    hasImages,
		HasPrompts:   hasPrompts,
		AutoPlatform: false,
		OnlyPlatform: a.selectedPlatform(),
		Wanted:       wanted,
		Accounts:     snaps,
		Now:          time.Now(),
	})
}

func (a *App) startTasks() {
	if a.renameUpdateActive() || len(a.browserPending) > 0 {
		return
	}
	plan := a.workbenchPlan(a.configuredBrowsers())
	if plan.Action != StartGenerate {
		return
	}
	paths := a.batchImages()
	if a.washing() {
		paths = a.washPendingPaths()
	} else if a.fissioning() {
		if a.skipImages {
			paths = nil
		} else if len(paths) > 1 {
			paths = paths[:1]
		}
	} else if a.statePage == pageHome && a.batchMode == batchText {
		paths = nil
	}
	a.runQueue(plan.Platforms, a.taskPromptList(), paths, nil)
}

func (a *App) retryTasks(items []tasks.Task) {
	if a.running || len(items) == 0 || a.engine == nil {
		return
	}
	var paths []string
	if a.fissioning() {
		hasImageTask := false
		for _, task := range items {
			if len(task.Images) > 0 {
				hasImageTask = true
				break
			}
		}
		if hasImageTask {
			if len(a.sources) != 1 {
				a.progText = "请先添加该结果对应的母图"
				return
			}
			for _, task := range items {
				if len(task.Images) != 1 || !sameFissionSource(task.Images[0], a.sources[0].Path) {
					a.progText = "请切换到该结果对应的母图再重新生成"
					return
				}
			}
			paths = []string{a.sources[0].Path}
		}
	}
	var platforms []string
	seenPlat := map[string]bool{}
	var promptList []string
	for _, t := range items {
		if !seenPlat[t.Platform] {
			seenPlat[t.Platform] = true
			platforms = append(platforms, t.Platform)
		}
		promptList = append(promptList, t.Prompt)
	}
	a.runQueue(platforms, promptList, paths, items)
}

func (a *App) runQueue(platforms, promptList, paths []string, retry []tasks.Task) {
	if a.engine == nil || a.running || a.renameUpdateActive() || len(a.browserPending) > 0 || !a.canEditWorkspace(a.selectedPlatform(), a.statePage) {
		return
	}
	if retry == nil && !a.fissioning() {
		if err := a.currentPromptParts().validate(); err != nil {
			a.progText = err.Error()
			logging.Log.Errorf("%s", a.progText)
			return
		}
	}
	for _, platform := range platforms {
		if _, ok := provider.ByName(platform); ok {
			if err := a.outputSizeFor(platform).ValidateFor(platform); err != nil {
				a.progText = platform + "输出尺寸：" + err.Error()
				logging.Log.Errorf("%s", a.progText)
				return
			}
		}
	}
	rows := a.configuredBrowsers()
	for _, platform := range platforms {
		if _, ok := provider.ByName(platform); !ok {
			continue
		}
		kinds := browser.AccountEngines(rows, platform, a.browserBackend)
		ready := false
		for _, kind := range kinds {
			if _, ready = browser.InstalledRuntime(browser.ConfigDir(), kind); ready {
				break
			}
		}
		if !ready {
			a.refreshDetected()
			if !a.runtimeBusy && browser.RuntimeSupported(runtime.GOOS, runtime.GOARCH, a.browserBackend) {
				a.runtimeStatus = "请先安装 " + browser.CanonicalBackend(a.browserBackend) + "，再返回任务页重试"
			}
			a.tab = pageBrowser
			a.emit("shell", "browsers")
			return
		}
	}
	dir, err := EnsureOutputDir(DefaultOutputDir(a.outputPath, mustWd()))
	if err != nil {
		a.progText = HumanReason(err.Error())
		logging.Log.Errorf("创建输出文件夹失败: %v", err)
		return
	}
	if strings.TrimSpace(a.outputPath) == "" {
		a.outputPath = dir
	}
	a.saveSettings()
	opts := a.taskOptions(platforms, promptList, paths)
	opts.OutputPath = dir
	page := a.statePage
	previousView := a.engine.View()
	previous := a.stateOf(page)
	slot := workspaceSlot{platform: a.selectedPlatform(), page: page}
	previousStamps := a.stamps[slot]
	var retryBase []tasks.Task
	if retry != nil && (page == pageFission || slices.ContainsFunc(previous.queue, tasks.Task.RequiresIndividualReview)) {
		retryBase = slices.Clone(previous.queue)
	}
	a.retryBase = retryBase
	if page == pageFission && retry != nil {
		retrying := make(map[int]bool, len(retry))
		for _, item := range retry {
			retrying[item.Index] = true
		}
		for _, item := range previous.queue {
			if item.Status == tasks.StatusSuccess && len(item.Results) == 1 && !retrying[item.Index] {
				opts.FissionKeepPaths = append(opts.FissionKeepPaths, item.Results[0])
			}
		}
	}
	previousRunPage, previousRunPlatform, previousUseRunView := a.runPage, a.runPlatform, a.useRunView
	runPlatform := a.selectedPlatform()
	a.runPage = page
	a.runPlatform = runPlatform
	a.running = true
	a.useRunView = false
	a.resultsDoneOpen = true
	a.rewashUndo = nil
	var rebuilt []tasks.Task
	if retry != nil {
		rebuilt = tasks.RebuildRetry(retry)
		pending := mergeRetryQueue(retryBase, rebuilt)
		a.onPage(page, func() {
			a.queue = pending
			a.progress = 0
			if len(pending) > 0 {
				a.progText = fmt.Sprintf("0 / %d", len(pending))
			} else {
				a.progText = ""
			}
		})
	} else {
		a.progress = 0
		a.progText = ""
	}
	if !a.persistWorkspaceFor(runPlatform, page) {
		a.onPage(page, func() {
			a.queue, a.progress = previous.queue, previous.progress
			a.progText = "保存任务记录失败，未开始任务，请检查配置数据库"
		})
		a.running = false
		a.retryBase = nil
		a.runPage, a.runPlatform, a.useRunView = previousRunPage, previousRunPlatform, previousUseRunView
		return
	}
	a.resultRunSerial++
	if page == pageWash {
		a.beginWashRun(paths, rebuilt)
	}
	a.engine.SetSolver(captcha.Build(a.captchaConfig()))
	a.emit("workbench", "shell")
	go func() {
		onTask := func(task tasks.Task) {
			a.postUI(func() {
				a.useRunView = true
				if page == pageWash {
					a.onWorkspace(runPlatform, page, func() { a.applyWashTask(task) })
				}
				a.scheduleRunWorkspaceUpdateFor(runPlatform, page)
			})
		}
		onProgress := func(p tasks.Progress) {
			a.postUI(func() {
				a.useRunView = true
				a.onWorkspace(runPlatform, page, func() {
					if p.Total > 0 {
						a.progress = float64(p.Done) / float64(p.Total)
					}
					a.progText = fmt.Sprintf("%d / %d", p.Done, p.Total)
				})
				a.scheduleRunWorkspaceUpdateFor(runPlatform, page)
			})
		}
		var runErr error
		if retry != nil {
			runErr = a.engine.Retry(context.Background(), opts, retry, onTask, onProgress)
		} else {
			runErr = a.engine.Run(context.Background(), opts, onTask, onProgress)
		}
		var finished []tasks.Task
		if view := a.engine.View(); view != nil && view != previousView {
			finished = mergeRetryQueue(retryBase, view.Snapshot())
			if page == pageFission {
				finished = tasks.ReviewFissionResults(finished, retry)
			}
		}
		a.postUI(func() {
			a.running = false
			a.useRunView = false
			a.retryBase = nil
			if a.browserDrawer != nil && a.manager != nil && !a.manager.IsRunning(a.browserDrawer.row.ID) {
				a.closeBrowserDrawer()
			}
			if a.manager != nil {
				for i := range a.browserRows {
					a.browserRows[i].IsRunning = a.manager.IsRunning(a.browserRows[i].ID)
				}
			}
			a.onWorkspace(runPlatform, page, func() {
				if finished != nil {
					a.queue = finished
				} else {
					a.queue, a.progress = previous.queue, previous.progress
					a.setWorkspaceStamps(slot, previousStamps)
				}
				if page == pageWash {
					a.applyWashQueue(a.queue)
				}
				if runErr != nil {
					a.progText = HumanReason(runErr.Error())
					logging.Log.Errorf("%s任务终止: %v", pageLabel(page), runErr)
				} else {
					a.progText = taskResultSummary(a.queue)
				}
			})
			a.cancelRunWorkspaceUpdate()
			a.persistWorkspaceFor(runPlatform, page)
			a.maybeInstallPending()
			a.emit("workbench", "shell", "browsers")
		})
	}()
}

func (a *App) batchImages() []string {
	if len(a.sources) == 0 {
		return nil
	}
	paths := make([]string, 0, len(a.sources))
	for _, si := range a.sources {
		paths = append(paths, si.Path)
	}
	return paths
}

func (a *App) addLoaded(page int, loaded []sourceImage) {
	a.addLoadedFor(a.selectedPlatform(), page, loaded)
}

func (a *App) addLoadedFor(platform string, page int, loaded []sourceImage) {
	if len(loaded) == 0 || !a.canEditWorkspace(platform, page) {
		return
	}
	switchedToImage := false
	a.onWorkspace(platform, page, func() {
		if page == pageFission {
			a.sources = loaded[:1]
			a.srcSel = 0
			a.skipImages = false
			if a.store != nil {
				a.store.SetInt(platformSettingKey(platform, "fission_skip_images"), 0)
			}
		} else {
			a.appendSources(loaded, page == pageWash)
			if page == pageHome {
				switchedToImage = a.switchBatchMode(batchImage, true)
				if !switchedToImage && a.store != nil {
					a.store.Set(platformSettingKey(platform, "batch_mode"), "image")
				}
			}
		}
	})
	a.persistWorkspaceFor(platform, page)
	if switchedToImage {
		a.pushToast("info", fmt.Sprintf("已导入 %d 张参考图，已切换至图生图", len(loaded)))
	}
	a.emit("workbench")
}

func taskResultSummary(queue []tasks.Task) string {
	tally := TallyTasks(queue)
	summary := fmt.Sprintf("成功 %d · 失败 %d · 待验证 %d", tally.Done, tally.Failed, tally.Needs)
	if tally.Review > 0 {
		summary += fmt.Sprintf(" · 需核对 %d", tally.Review)
	}
	return summary + fmt.Sprintf(" · 未完成 %d", tally.Incomplete())
}

// ---- Result grouping, lanes & status helpers ----

type resultTile struct {
	key  string
	task tasks.Task
	path string
}

type resultRow struct {
	key     string
	header  bool
	issue   bool
	title   string
	summary string
	tiles   []resultTile
}

type resultAccountBucket struct {
	key       string
	title     string
	running   int
	awaitUser int
	tiles     []resultTile
}

func (a *App) classifyResultRows(items []tasks.Task, cols int) (activeRows, issueRows []resultRow, doneTiles []resultTile, doneTasks int) {
	return a.classifyResultRowsWithBrowsers(items, cols, a.configuredBrowsers())
}

func (a *App) classifyResultRowsWithBrowsers(items []tasks.Task, cols int, browsers []store.Browser) (activeRows, issueRows []resultRow, doneTiles []resultTile, doneTasks int) {
	if cols < 1 {
		cols = 1
	}
	byID := make(map[int64]string, len(browsers))
	for _, b := range browsers {
		byID[b.ID] = accountLabel(b)
	}
	var order []string
	buckets := map[string]*resultAccountBucket{}
	var issueTiles []resultTile
	for pos, task := range items {
		switch {
		case isTaskActiveStatus(task.Status):
			key, title := a.resultAccountGroup(task, byID)
			b := buckets[key]
			if b == nil {
				b = &resultAccountBucket{key: key, title: title}
				buckets[key] = b
				order = append(order, key)
			}
			b.running++
			if task.Status == tasks.StatusAwaitUser {
				b.awaitUser++
			}
			b.tiles = append(b.tiles, taskActiveTiles(task, pos)...)
		case task.Status == tasks.StatusSuccess:
			doneTasks++
			doneTiles = append(doneTiles, taskDoneTiles(task, pos)...)
		case task.Status == tasks.StatusFailed || task.Status == tasks.StatusNeedsUser || task.Status == tasks.StatusNeedsReview || (task.Status == tasks.StatusSkipped && task.Worked()):
			issueTiles = append(issueTiles, taskIssueTile(task, pos))
		}
	}
	if len(buckets) > 0 {
		ordered := make([]string, 0, len(buckets))
		added := make(map[string]bool, len(buckets))
		for _, b := range browsers {
			key := fmt.Sprintf("acct:%d", b.ID)
			if buckets[key] != nil && !added[key] {
				ordered = append(ordered, key)
				added[key] = true
			}
		}
		for _, key := range order {
			if !added[key] {
				ordered = append(ordered, key)
				added[key] = true
			}
		}
		for _, key := range ordered {
			b := buckets[key]
			summary := fmt.Sprintf("进行中 %d", b.running)
			if b.awaitUser > 0 {
				summary += fmt.Sprintf(" · 需要人工验证 %d", b.awaitUser)
			}
			activeRows = append(activeRows, resultRow{key: "h:" + key, header: true, title: b.title, summary: summary})
			for i := 0; i < len(b.tiles); i += cols {
				end := min(i+cols, len(b.tiles))
				activeRows = append(activeRows, resultRow{key: fmt.Sprintf("r:%s:%d", key, i), tiles: b.tiles[i:end]})
			}
		}
	}
	if len(issueTiles) > 0 {
		issueRows = append(issueRows, resultRow{key: "h:issues", header: true, title: "待处理", summary: fmt.Sprintf("%d 项", len(issueTiles))})
		for _, tile := range issueTiles {
			issueRows = append(issueRows, resultRow{key: "i:" + tile.key, issue: true, tiles: []resultTile{tile}})
		}
	}
	return activeRows, issueRows, doneTiles, doneTasks
}

func (a *App) resultAccountGroup(task tasks.Task, byID map[int64]string) (key, title string) {
	if task.BrowserID > 0 {
		title = strings.TrimSpace(byID[task.BrowserID])
		if title == "" {
			title = strings.TrimSpace(task.AccountName)
		}
		if title == "" {
			if plat := strings.TrimSpace(task.Platform); plat != "" {
				title = fmt.Sprintf("%s账号%d", plat, task.BrowserID)
			} else {
				title = fmt.Sprintf("账号%d", task.BrowserID)
			}
		}
		return fmt.Sprintf("acct:%d", task.BrowserID), title
	}
	if name := strings.TrimSpace(task.AccountName); name != "" {
		return "acct-name:" + name, name
	}
	plat := strings.TrimSpace(task.Platform)
	if plat == "" {
		return "plat:", "工作账号"
	}
	return "plat:" + plat, plat + "账号"
}

func taskActiveTiles(task tasks.Task, pos int) []resultTile {
	path := ""
	if len(task.Results) > 0 {
		path = task.Results[0]
	}
	return []resultTile{{key: fmt.Sprintf("a-%d-%d-%s", task.Index, pos, task.Status), task: task, path: path}}
}

func taskIssueTile(task tasks.Task, pos int) resultTile {
	path := ""
	if len(task.Results) > 0 {
		path = task.Results[0]
	}
	return resultTile{key: fmt.Sprintf("e-%d-%d-%s", task.Index, pos, task.Status), task: task, path: path}
}

func taskDoneTiles(task tasks.Task, pos int) []resultTile {
	if len(task.Results) == 0 {
		return []resultTile{{key: fmt.Sprintf("d-%d-%d", task.Index, pos), task: task}}
	}
	tiles := make([]resultTile, 0, len(task.Results))
	for i, path := range task.Results {
		tiles = append(tiles, resultTile{key: fmt.Sprintf("p-%d-%d-%d", task.Index, pos, i), task: task, path: path})
	}
	return tiles
}

func isTaskActiveStatus(status tasks.Status) bool {
	return status == tasks.StatusRunning || status == tasks.StatusRetry || status == tasks.StatusAwaitUser
}

func taskElapsedText(task tasks.Task, now time.Time) string {
	if isTaskActiveStatus(task.Status) {
		if task.StartedAt.IsZero() {
			return "耗时 0秒"
		}
		d := now.Sub(task.StartedAt)
		if d < 0 {
			d = 0
		}
		return "耗时 " + formatElapsedDuration(d, false)
	}
	if task.Elapsed > 0 {
		return "耗时 " + formatElapsedDuration(task.Elapsed, true)
	}
	return "耗时 --"
}

func formatElapsedDuration(d time.Duration, round bool) string {
	if d < 0 {
		d = 0
	}
	var sec int
	if round {
		sec = int((d + time.Second/2) / time.Second)
		if sec < 1 {
			sec = 1
		}
	} else {
		sec = int(d / time.Second)
	}
	if sec < 60 {
		return fmt.Sprintf("%d秒", sec)
	}
	return fmt.Sprintf("%d分%02d秒", sec/60, sec%60)
}

func taskSource(task tasks.Task) string {
	if len(task.Images) == 0 {
		return ""
	}
	return strings.TrimSpace(task.Images[0])
}

func tileTitle(tile resultTile) string {
	if tile.path != "" {
		return filepath.Base(tile.path)
	}
	if src := taskSource(tile.task); src != "" {
		return filepath.Base(src)
	}
	if line := oneLine(tile.task.Prompt); line != "" {
		return shortLine(line, 28)
	}
	return "未命名"
}

func tileStatus(task tasks.Task) string {
	switch task.Status {
	case tasks.StatusRunning, tasks.StatusRetry:
		return "进行中"
	case tasks.StatusSuccess:
		return "完成"
	case tasks.StatusFailed:
		return "失败"
	case tasks.StatusSkipped:
		return "已停止"
	case tasks.StatusPending:
		return "排队中"
	case tasks.StatusNeedsUser:
		return "待验证"
	case tasks.StatusAwaitUser:
		return "需要人工验证"
	default:
		if task.Status == "" {
			return "排队中"
		}
		return string(task.Status)
	}
}

func tileFailure(task tasks.Task) (reason, action string) {
	switch task.Status {
	case tasks.StatusFailed, tasks.StatusSkipped, tasks.StatusNeedsUser, tasks.StatusNeedsReview:
		hint := task.FailureHint()
		label := hint.Button
		if label == "" {
			label = "重试"
		}
		return hint.Sentence, label
	case tasks.StatusAwaitUser:
		return "点击「去验证」在内置浏览器中完成验证", ""
	default:
		return "", ""
	}
}

func filePresent(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (a *App) accountBoard(rows []store.Browser) tasks.Board {
	if a == nil {
		return tasks.Board{}
	}
	if rows == nil {
		rows = a.configuredBrowsers()
	}
	caps := tasks.CapsFrom(a.dailyCaps(), tasks.DefaultDailyCap)
	if a.engine != nil {
		return a.engine.AccountBoardRows(rows, time.Now(), caps)
	}
	return tasks.BoardFromCaps(rows, a.queue, caps, time.Now())
}

func (a *App) laneBrowsers() []store.Browser {
	return a.configuredBrowsers()
}

func laneAccountTitle(ln tasks.AccountLane) string {
	if name := strings.TrimSpace(ln.Name); name != "" {
		return name
	}
	return ln.Platform
}

func (a *App) replaceCardImage(taskIndex int, replacementPath string) error {
	replacementPath = strings.TrimSpace(replacementPath)
	if replacementPath == "" || a.running {
		return nil
	}
	items := a.queue
	for i := range items {
		if items[i].Index != taskIndex {
			continue
		}
		src := taskSource(items[i])
		if src == "" {
			continue
		}
		info, err := os.Stat(replacementPath)
		if err != nil || info.IsDir() {
			return fmt.Errorf("找不到替换图片")
		}
		dst := src
		if len(items[i].Results) > 0 && filePresent(items[i].Results[0]) {
			dst = items[i].Results[0]
		} else {
			outDir, err := EnsureOutputDir(DefaultOutputDir(a.outputPath, mustWd()))
			if err != nil {
				return err
			}
			dst = filepath.Join(outDir, filepath.Base(src))
		}
		data, err := os.ReadFile(replacementPath)
		if err != nil {
			return err
		}
		if !images.IsValidImageBytes(data) {
			return fmt.Errorf("所选文件不是有效图片")
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
		items[i].Results = []string{dst}
		items[i].Status = tasks.StatusSuccess
		items[i].Error = ""
		items[i].QualityNote = ""
		if a.statePage == pageWash {
			a.applyWashTask(items[i])
		}
		a.persistWorkspace(a.statePage)
		a.emit("workbench")
		return nil
	}
	return nil
}
