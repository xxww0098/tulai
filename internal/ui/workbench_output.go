package ui

import (
	"cmp"
	"slices"
	"strings"

	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

// ---- Output size & wash styles ----

const (
	outputOriginal = "原比例"
	outputRatio    = "宽高比"
)

const washStyleOriginal = "保持原风格"

type washStylePreset struct {
	label       string
	instruction string
}

var washStyles = []washStylePreset{
	{washStyleOriginal, ""},
	{"像素风格", "把选中的整幅图重新画成低分辨率的二维游戏像素画：以粗粒度逻辑像素块组织主体和背景，保持锐利清晰的像素边缘。画面各处都要有清楚可见的方形色块，主体轮廓、曲线和镶嵌线都呈粗方块阶梯，不能保留平滑矢量曲线。色块紧密无缝、内部纯色，不能给每个像素画边框、留缝或加圆点高光。去除原图的细格线、填色数字、印刷网点、珠粒与纸面纹理；不要在高清原图上叠加网格，也不要做成拼豆或钻石画。保留主体主要形状和颜色，图案内部必要的深色轮廓可以由方块组成。"},
	{"水彩插画", "使用透明水彩叠色、柔和晕染和轻微纸面肌理，呈现二维水彩插画。"},
	{"油画风格", "使用可见的油画笔触、丰富的色彩层次和适度画布肌理，呈现二维油画。"},
	{"动漫插画", "使用清晰线条、概括的色块和柔和赛璐璐光影，呈现二维动漫插画。"},
	{"扁平插画", "使用简洁轮廓、平整色块和少量阴影，呈现二维扁平插画。"},
	{"国风水墨", "使用水墨笔触、墨色浓淡和适度留白，呈现二维中国风水墨画。"},
	{"黑白线稿", "转换为纯黑白线稿：白底、黑色轮廓和必要细节线条，不使用任何彩色、灰度阴影或彩色填充，适合印刷和上色。"},
	{"复古版画", "使用版画式刻线、有限色彩和轻微复古纸感，呈现二维复古版画。"},
}

var ratioFriendlySuffix = map[string]string{
	"1:1":  "正方形",
	"4:3":  "标准横",
	"3:4":  "标准竖",
	"16:9": "宽屏",
	"9:16": "竖屏",
	"3:2":  "相机横",
	"2:3":  "海报竖",
	"21:9": "超宽屏",
	"4:5":  "社媒竖",
	"5:4":  "画框横",
}

type outputPresetSpec struct {
	label  string
	ratio  string
	isAuto bool
}

type outputSizePrefs struct {
	mode       string
	preset     string
	ratio      string
	resolution string
}

func outputRatioLabel(ratio string) string {
	norm := store.CanonicalRatioToken(ratio)
	if norm == "" {
		return strings.TrimSpace(ratio)
	}
	if desc, ok := ratioFriendlySuffix[norm]; ok {
		return norm + "（" + desc + "）"
	}
	return norm
}

func outputPresetsForCaps(caps store.ProviderOutputCaps) []outputPresetSpec {
	out := make([]outputPresetSpec, 0, len(caps.Ratios)+1)
	if caps.SupportsAuto {
		lbl := strings.TrimSpace(caps.AutoLabel)
		if lbl == "" {
			lbl = "自动"
		}
		out = append(out, outputPresetSpec{label: lbl, ratio: "", isAuto: true})
	}
	ratios := make([]string, 0, len(caps.Ratios))
	for _, r := range caps.Ratios {
		if norm := store.CanonicalRatioToken(r); norm != "" {
			ratios = append(ratios, norm)
		}
	}
	// 网页菜单顺序各家不同（Gemini 是 1:1、9:16、3:4…），下拉统一按从竖到横排列，方便查找。
	slices.SortStableFunc(ratios, func(a, b string) int { return cmp.Compare(ratioValue(a), ratioValue(b)) })
	for _, norm := range ratios {
		out = append(out, outputPresetSpec{label: outputRatioLabel(norm), ratio: norm})
	}
	return out
}

// ratioValue 返回 W:H 的宽高比数值；解析失败时返回 0。
func ratioValue(ratio string) float64 {
	w, h, err := tasks.ParseRatioLine(ratio)
	if err != nil {
		return 0
	}
	return float64(w) / float64(h)
}

func outputPresetLabelsForCaps(caps store.ProviderOutputCaps) []string {
	specs := outputPresetsForCaps(caps)
	labels := make([]string, 0, len(specs))
	for _, p := range specs {
		labels = append(labels, p.label)
	}
	return labels
}

func outputRatiosFor(platform string) []string {
	return slices.Clone(store.DefaultProviderOutputCaps(platform).Ratios)
}

func outputPresetsFor(platform string) []outputPresetSpec {
	return outputPresetsForCaps(store.DefaultProviderOutputCaps(platform))
}

func outputPresetLabels() []string {
	return outputPresetLabelsFor("")
}

func outputPresetLabelsFor(platform string) []string {
	return outputPresetLabelsForCaps(store.DefaultProviderOutputCaps(platform))
}

func normalizeRatioInCaps(caps store.ProviderOutputCaps, raw string) string {
	want := store.CanonicalRatioToken(raw)
	if want == "" {
		return ""
	}
	for _, r := range caps.Ratios {
		if store.CanonicalRatioToken(r) == want {
			return want
		}
	}
	return ""
}

func normalizeResolutionInCaps(caps store.ProviderOutputCaps, raw string) string {
	want := store.CanonicalResolutionToken(raw)
	if want == "" {
		return ""
	}
	for _, r := range caps.Resolutions {
		if strings.EqualFold(r, want) {
			return r
		}
	}
	return ""
}

func defaultResolutionInCaps(caps store.ProviderOutputCaps) string {
	if len(caps.Resolutions) == 0 {
		return ""
	}
	if def := normalizeResolutionInCaps(caps, caps.DefaultResolution); def != "" {
		return def
	}
	return caps.Resolutions[0]
}

func isAutoLabelToken(caps store.ProviderOutputCaps, raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	if caps.AutoLabel != "" && strings.EqualFold(s, caps.AutoLabel) {
		return true
	}
	if caps.AutoValue != "" && strings.EqualFold(s, caps.AutoValue) {
		return true
	}
	switch strings.ToLower(s) {
	case "original", "auto", "smart", "default", "原比例", "自动比例", "自动", "智能比例", "智能", "默认比例", "默认":
		return true
	}
	return false
}

func washStyleLabels() []string {
	labels := make([]string, 0, len(washStyles))
	for _, style := range washStyles {
		labels = append(labels, style.label)
	}
	return labels
}

func washStyleInstruction(label string) string {
	for _, style := range washStyles {
		if style.label == label && style.instruction != "" {
			return "本次洗图风格：" + style.label + "。" + style.instruction +
				"只对选中的单幅主图应用此风格，封面拼版的其他格和分隔线一律不要；风格转换优先于先前的其他风格要求，包括保留原画风、笔触和纹理。尽量保留所选单幅内主体的数量、位置与关键特征；彩色风格保留画面原有背景的颜色和明暗，不将深色背景自动替换为白色，白底线稿按风格要求处理。只输出平面图案。画面四角、边缘及内部不得新增签名、花押、作者印章、版权符号、水印或类似字母的手写笔迹；去除原有署名和水印后，用周围图案与纹理自然补全，不添加新文字或实物载体。"
		}
	}
	return ""
}

func (a *App) loadWashStyle() {
	if a.store == nil {
		a.washStyle = washStyleOriginal
		return
	}
	a.washStyle = pickStr(a.store.Get("wash_style"), washStyleOriginal, washStyleLabels())
}

func (a *App) saveWashStyle() {
	if a.store == nil {
		return
	}
	a.store.Set("wash_style", a.washStyle)
}

func (a *App) outputCapsFor(platform string) store.ProviderOutputCaps {
	if !store.OutputCapsSupportedPlatform(platform) {
		platform = provider.NameDoubao
	}
	if a == nil {
		return store.DefaultProviderOutputCaps(platform)
	}
	if a.outputCaps == nil {
		a.outputCaps = map[string]store.ProviderOutputCaps{}
	}
	cached, hasCached := a.outputCaps[platform]
	if a.store != nil {
		if stored, ok := a.store.GetOutputCaps(platform); ok {
			if !hasCached || stored.SyncedAt > cached.SyncedAt {
				a.outputCaps[platform] = stored
				cached = stored
				hasCached = true
			}
		}
	}
	if hasCached && len(cached.Ratios) > 0 {
		return cached
	}
	return store.DefaultProviderOutputCaps(platform)
}

func (a *App) outputPrefsPtr(platform string) *outputSizePrefs {
	return &a.providerCfgByName(platform).output
}

func (a *App) outputPrefsFor(platform string) *outputSizePrefs {
	caps := a.outputCapsFor(platform)
	p := a.outputPrefsPtr(platform)
	p.reconcileWithCaps(caps)
	return p
}

func (a *App) activeOutputPrefs() *outputSizePrefs {
	return a.outputPrefsFor(a.selectedPlatform())
}

func outputStorePrefix(platform string) string {
	if spec, ok := provider.ByName(platform); ok {
		return spec.OutputPrefPrefix()
	}
	return provider.MustByID(provider.Doubao).OutputPrefPrefix()
}

func (p *outputSizePrefs) ensureInit() {
	p.reconcileWithCaps(store.DefaultProviderOutputCaps(provider.NameDoubao))
}

func (p *outputSizePrefs) ensureInitFor(platform string) {
	p.reconcileWithCaps(store.DefaultProviderOutputCaps(platform))
}

func (p *outputSizePrefs) reconcileWithCaps(caps store.ProviderOutputCaps) {
	if p.mode == outputRatio {
		if picked := normalizeRatioInCaps(caps, p.ratio); picked != "" {
			p.ratio = picked
			p.preset = outputRatioLabel(picked)
		} else {
			p.mode = ""
			p.ratio = ""
			p.preset = ""
		}
	}
	if p.mode != outputRatio {
		if caps.SupportsAuto {
			p.mode = outputOriginal
			p.ratio = ""
			if lbl := strings.TrimSpace(caps.AutoLabel); lbl != "" {
				p.preset = lbl
			} else {
				p.preset = "自动"
			}
		} else {
			fallback := normalizeRatioInCaps(caps, caps.DefaultRatio)
			if fallback == "" && len(caps.Ratios) > 0 {
				fallback = store.CanonicalRatioToken(caps.Ratios[0])
			}
			if fallback != "" {
				p.mode = outputRatio
				p.ratio = fallback
				p.preset = outputRatioLabel(fallback)
			} else {
				p.mode = outputOriginal
				p.ratio = ""
				p.preset = outputOriginal
			}
		}
	}
	if len(caps.Resolutions) == 0 {
		p.resolution = ""
	} else if norm := normalizeResolutionInCaps(caps, p.resolution); norm != "" {
		p.resolution = norm
	} else {
		p.resolution = defaultResolutionInCaps(caps)
	}
}

func normalizeOutputRatio(raw string) string {
	return normalizeOutputRatioFor("", raw)
}

func normalizeOutputRatioFor(platform, raw string) string {
	return normalizeRatioInCaps(store.DefaultProviderOutputCaps(platform), raw)
}

func loadPlatformOutputPrefs(s *store.Store, platform string, caps store.ProviderOutputCaps) outputSizePrefs {
	var p outputSizePrefs
	if s == nil {
		p.reconcileWithCaps(caps)
		return p
	}
	prefix := outputStorePrefix(platform)
	rawMode := strings.TrimSpace(s.Get(prefix + "size_mode"))
	ratio := normalizeRatioInCaps(caps, s.Get(prefix+"ratio"))
	res := normalizeResolutionInCaps(caps, s.Get(prefix+"resolution"))
	if rawMode == outputRatio && ratio != "" {
		p.mode = outputRatio
		p.ratio = ratio
	} else if caps.SupportsAuto {
		p.mode = outputOriginal
	}
	p.resolution = res
	p.reconcileWithCaps(caps)
	return p
}

func savePlatformOutputPrefs(s *store.Store, platform string, p outputSizePrefs, caps store.ProviderOutputCaps) {
	if s == nil {
		return
	}
	prefix := outputStorePrefix(platform)
	p.reconcileWithCaps(caps)
	s.Set(prefix+"size_mode", p.mode)
	s.Set(prefix+"ratio", p.ratio)
	s.Set(prefix+"resolution", p.resolution)
	s.Set(prefix+"width", "")
	s.Set(prefix+"height", "")
	s.SetInt(prefix+"crop", 0)
}

func (a *App) loadOutputSize() {
	if a.outputCaps == nil {
		a.outputCaps = map[string]store.ProviderOutputCaps{}
	}
	for _, spec := range provider.All() {
		if a.store != nil {
			if cached, ok := a.store.GetOutputCaps(spec.Name); ok {
				a.outputCaps[spec.Name] = cached
			}
		}
		a.providerCfg(spec.ID).output = loadPlatformOutputPrefs(a.store, spec.Name, a.outputCapsFor(spec.Name))
	}
}

func (a *App) saveOutputSize() {
	for _, spec := range provider.All() {
		savePlatformOutputPrefs(a.store, spec.Name, a.providerCfg(spec.ID).output, a.outputCapsFor(spec.Name))
	}
}

func (p *outputSizePrefs) syncPreset() {
	p.reconcileWithCaps(store.DefaultProviderOutputCaps(provider.NameDoubao))
}

func (p *outputSizePrefs) syncPresetFor(platform string) {
	p.reconcileWithCaps(store.DefaultProviderOutputCaps(platform))
}

func (p *outputSizePrefs) applyPresetForCaps(caps store.ProviderOutputCaps, label string) bool {
	label = strings.TrimSpace(label)
	for _, spec := range outputPresetsForCaps(caps) {
		if spec.label != label {
			continue
		}
		if spec.ratio != "" {
			p.mode = outputRatio
			p.ratio = spec.ratio
			p.preset = spec.label
		} else if caps.SupportsAuto {
			p.mode = outputOriginal
			p.ratio = ""
			p.preset = spec.label
		}
		p.reconcileWithCaps(caps)
		return true
	}
	if caps.SupportsAuto && isAutoLabelToken(caps, label) {
		p.mode = outputOriginal
		p.ratio = ""
		p.reconcileWithCaps(caps)
		return true
	}
	return false
}

func (p *outputSizePrefs) update(preset, mode, ratio string) {
	p.updateForCaps(store.DefaultProviderOutputCaps("豆包"), preset, mode, ratio)
}

func (p *outputSizePrefs) updateFor(platform, preset, mode, ratio string) {
	p.updateForCaps(store.DefaultProviderOutputCaps(platform), preset, mode, ratio)
}

func (p *outputSizePrefs) updateForCaps(caps store.ProviderOutputCaps, preset, mode, ratio string) {
	p.reconcileWithCaps(caps)
	preset = strings.TrimSpace(preset)
	if preset != "" {
		if p.applyPresetForCaps(caps, preset) {
			return
		}
		if picked := normalizeRatioInCaps(caps, preset); picked != "" {
			p.mode = outputRatio
			p.ratio = picked
			p.reconcileWithCaps(caps)
			return
		}
		// Reject unsupported or custom preset labels; keep existing valid selection.
		p.reconcileWithCaps(caps)
		return
	}
	trimmedMode := strings.TrimSpace(mode)
	switch {
	case trimmedMode == "original" || trimmedMode == outputOriginal || (trimmedMode != "" && isAutoLabelToken(caps, trimmedMode)):
		if caps.SupportsAuto {
			p.mode = outputOriginal
			p.ratio = ""
			p.reconcileWithCaps(caps)
		}
		return
	case trimmedMode == "ratio" || trimmedMode == outputRatio || trimmedMode == "":
		trimmed := strings.TrimSpace(ratio)
		if trimmed == "" {
			if caps.SupportsAuto {
				p.mode = outputOriginal
				p.ratio = ""
				p.reconcileWithCaps(caps)
			}
			return
		}
		if picked := normalizeRatioInCaps(caps, trimmed); picked != "" {
			p.mode = outputRatio
			p.ratio = picked
			p.reconcileWithCaps(caps)
			return
		}
	}
	p.reconcileWithCaps(caps)
}

func (p *outputSizePrefs) updateResolutionForCaps(caps store.ProviderOutputCaps, resolution string) bool {
	p.reconcileWithCaps(caps)
	if len(caps.Resolutions) == 0 {
		return false
	}
	picked := normalizeResolutionInCaps(caps, resolution)
	if picked == "" {
		return false
	}
	p.resolution = picked
	p.reconcileWithCaps(caps)
	return true
}

func (p outputSizePrefs) taskOutputSizeForCaps(caps store.ProviderOutputCaps) tasks.OutputSize {
	p.reconcileWithCaps(caps)
	out := tasks.OutputSize{
		Resolution:         p.resolution,
		AllowedRatios:      slices.Clone(caps.Ratios),
		AllowedResolutions: slices.Clone(caps.Resolutions),
	}
	if p.mode == outputRatio {
		if picked := normalizeRatioInCaps(caps, p.ratio); picked != "" {
			out.Ratio = picked
		}
	} else if caps.SupportsAuto {
		out.AutoValue = caps.AutoValue
	}
	return out
}

func (a *App) outputSizeFor(platform string) tasks.OutputSize {
	caps := a.outputCapsFor(platform)
	return a.outputPrefsFor(platform).taskOutputSizeForCaps(caps)
}
