package ui

import (
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/xxww0098/tulai/internal/imageedit"
)

// Edit history contains only rendering parameters. Decoded images, file
// selection, output paths and running jobs must never be restored by Undo.
type editSnapshot struct {
	opts                           imageedit.Options
	enabled                        editFeatureSet
	uniform                        bool
	fileOps                        map[string]imageedit.Options
	mode                           string
	width, height                  int
	widthText, heightText, quality string
}

func (st *imageEditState) snapshot() editSnapshot {
	return editSnapshot{
		opts: st.opts, enabled: st.enabled, uniform: st.uniformCrop, fileOps: maps.Clone(st.fileOps),
		mode: st.mode, width: st.dimW, height: st.dimH, widthText: st.dimWText, heightText: st.dimHText, quality: st.quality,
	}
}

func (st *imageEditState) remember(before editSnapshot, group string) {
	if reflect.DeepEqual(before, st.snapshot()) {
		return
	}
	if group == "" || st.lastChange != group || time.Since(st.lastChangeAt) > 550*time.Millisecond {
		if len(st.undo) >= 60 {
			st.undo = slices.Delete(st.undo, 0, 1)
		}
		st.undo = append(st.undo, before)
	}
	st.redo = nil
	st.lastChange, st.lastChangeAt = group, time.Now()
}

func (st *imageEditState) stepHistory(redo bool) {
	from, to := &st.undo, &st.redo
	if redo {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return
	}
	*to = append(*to, st.snapshot())
	p := (*from)[n-1]
	*from = slices.Delete(*from, n-1, n)
	st.opts, st.enabled, st.uniformCrop, st.fileOps = p.opts, p.enabled, p.uniform, p.fileOps
	st.mode, st.dimW, st.dimH = p.mode, p.width, p.height
	st.dimWText, st.dimHText, st.quality = p.widthText, p.heightText, p.quality
	st.lastChange = ""
	st.liveBox = nil
	st.notice = ""
}

func editToolsSnapshot(t *imageedit.BatchTools) imageedit.BatchTools {
	var out imageedit.BatchTools
	if t != nil {
		out = *t
		out.Tuning = maps.Clone(t.Tuning)
		out.Layers = slices.Clone(t.Layers)
		out.AutoErase = slices.Clone(t.AutoErase)
		out.Erase = slices.Clone(t.Erase)
	}
	if out.Tuning == nil {
		out.Tuning = map[string]int{}
	}
	if out.Layers == nil {
		out.Layers = []imageedit.Layer{}
	}
	if out.Erase == nil {
		out.Erase = []imageedit.Region{}
	}
	if out.AutoErase == nil {
		out.AutoErase = []string{}
	}
	return out
}

func editToolChips(t *imageedit.BatchTools) []editChip {
	if !t.Active() {
		return nil
	}
	var chips []editChip
	add := func(id, label string) { chips = append(chips, editChip{id, label}) }
	if len(t.Erase) > 0 || len(t.AutoErase) > 0 {
		add("erase", "AI消除")
	}
	if t.Background != "" {
		add("background", "抠图换背景")
	}
	if t.Enhance != "" {
		add("enhance", "AI变清晰")
	}
	for _, kind := range []struct{ id, label string }{{"watermark", "加水印"}, {"text", "加文字"}, {"sticker", "加贴纸"}} {
		for _, l := range t.Layers {
			if l.Kind == kind.id {
				add(kind.id, kind.label)
				break
			}
		}
	}
	if t.Compress != "" {
		add("compress", "图片压缩")
	}
	if t.Rename {
		add("rename", "重命名")
	}
	if t.Filter != "" {
		add("filter", "滤镜·"+t.Filter)
	}
	if len(t.Tuning) > 0 {
		add("tuning", "调色与精修")
	}
	if t.PadColor != "" {
		add("padding", "背景填充")
	}
	return chips
}
