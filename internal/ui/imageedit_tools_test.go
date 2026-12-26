package ui

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/imageedit"
	"github.com/xxww0098/tulai/internal/mcpserver"
	"github.com/xxww0098/tulai/internal/store"
)

func (a *App) editRenderPreview(path string, opts imageedit.Options, gen int) {
	a.renderEditPreview(context.Background(), path, opts, gen)
}

func batchFixture(t *testing.T, paths ...string) (*App, *ImageEditService) {
	t.Helper()
	a := &App{}
	a.editEnsureMaps()
	a.edit.mode = "crop"
	a.edit.uniformCrop = true
	a.editAddPaths(paths)
	t.Cleanup(func() { a.stopEditForShutdown() })
	return a, &ImageEditService{app: a}
}

func waitBatch(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for a.edit.running {
		a.flushUIUpdates()
		if time.Now().After(deadline) {
			t.Fatal("批处理超时")
		}
		if a.edit.running {
			time.Sleep(time.Millisecond)
		}
	}
	if !a.edit.resultOpen {
		t.Fatalf("未返回批处理结果 %s", a.edit.notice)
	}
}

func TestImageEditToolHistoryAndRecipePersistence(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "edit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, s := batchFixture(t)
	a.store = db
	next := imageedit.BatchTools{Tuning: map[string]int{"exposure": 10, "tint": 3}, Layers: []imageedit.Layer{{Kind: "text", Text: "子夜", Size: 30, Opacity: 75, X: .25, Y: .45}}}
	if err = s.EditSetTools(ctx, next, "exposure"); err != nil {
		t.Fatal(err)
	}
	next.Tuning["exposure"] = 31
	if a.edit.opts.Tools.Tuning["exposure"] != 10 {
		t.Fatal("保留了调用方可变映射")
	}
	if err = s.EditSetTools(ctx, next, "exposure"); err != nil {
		t.Fatal(err)
	}
	s.EditSaveRecipe(ctx, "文字和调色")
	next.Layers[0].Text = "更改"
	s.EditResetFeature(ctx, "light")
	view := s.GetImageEditState(ctx)
	if !view.CanUndo || view.Tools.Tuning["tint"] != 3 || view.Tools.Tuning["exposure"] != 0 || view.Tools.Layers[0].Text != "子夜" {
		t.Fatalf("单工具重置异常 %+v", view.Tools)
	}
	s.EditHistory(ctx, false)
	if a.edit.opts.Tools.Tuning["exposure"] != 31 {
		t.Fatal("撤销重置失败")
	}
	s.EditHistory(ctx, false)
	if a.edit.opts.Tools != nil || len(a.edit.undo) != 0 {
		t.Fatal("同一滑块连续变更应一次撤销")
	}
	s.EditHistory(ctx, true)
	if a.edit.opts.Tools.Tuning["exposure"] != 31 {
		t.Fatal("重做丢失变更")
	}
	s.EditSetField(ctx, "rotateRight", "1")
	if len(a.edit.redo) != 0 {
		t.Fatal("新修改应清除重做")
	}
	s.EditClearAll(ctx)
	s.EditApplyRecipe(ctx, 0)
	if a.edit.opts.Tools == nil || a.edit.opts.Tools.Layers[0].Text != "子夜" || a.edit.opts.Rotate != 0 {
		t.Fatalf("配方恢复异常 %+v", a.edit.opts)
	}
	if err = s.EditSetSave(ctx, EditSaveDTO{Mode: "overwrite"}, "", ""); err != nil {
		t.Fatal(err)
	}
	another := &App{store: db}
	another.loadImageEditSettings()
	if len(another.edit.recipes) != 1 || another.edit.opts.Tools.Tuning["exposure"] != 31 || another.edit.save.Mode == "overwrite" {
		t.Fatalf("重新打开工具失败 %+v", another.edit.opts)
	}
}

func TestImageEditHistoryPreservesSaveSettings(t *testing.T) {
	ctx := context.Background()
	a, s := batchFixture(t)
	s.EditSetField(ctx, "rotateRight", "1")
	dir := t.TempDir()
	save := EditSaveDTO{Mode: "custom", Subfolder: true}
	if err := s.EditSetSave(ctx, save, dir, "_副本"); err != nil {
		t.Fatal(err)
	}
	s.EditHistory(ctx, false)
	if a.edit.opts.Rotate != 0 || a.edit.save != save || a.edit.outDir != dir || a.edit.suffix != "_副本" {
		t.Fatal("撤销图片操作不应回退保存路径或文件名后缀")
	}
	s.EditHistory(ctx, true)
	s.EditClearAll(ctx)
	if a.edit.suffix != "_副本" {
		t.Fatal("清空功能不应重置保存设置")
	}
}

func TestImageEditSaveScopeRetryAndBytes(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first := filepath.Join(dir, "one.png")
	second := filepath.Join(dir, "two.png")
	third := filepath.Join(dir, "three.png")
	editTestImage(t, first, 61, 30)
	editTestImage(t, third, 63, 32)
	if err := os.WriteFile(second, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	a, s := batchFixture(t, first, second, third)
	before, _ := os.ReadFile(first)
	if err := s.EditSetSave(ctx, EditSaveDTO{Mode: "custom", Subfolder: true}, filepath.Join(dir, "out"), "_副本"); err != nil {
		t.Fatal(err)
	}
	if err := s.EditSetTools(ctx, imageedit.BatchTools{Rename: true, Prefix: "商品", Start: 8, Digits: 3}, ""); err != nil {
		t.Fatal(err)
	}
	s.EditRunBatch(ctx)
	waitBatch(t, a)
	output := a.edit.lastDir
	if ok, failed := a.editRunCounts(); ok != 2 || failed != 1 {
		t.Fatalf("第一轮 %d/%d", ok, failed)
	}
	after, err := os.ReadFile(filepath.Join(output, "商品008_副本.png"))
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("仅重命名不应重编码 %v", err)
	}
	if _, err := os.Stat(filepath.Join(output, "商品010_副本.png")); err != nil {
		t.Fatal(err)
	}
	editTestImage(t, second, 62, 31)
	s.EditRetryFailed(ctx)
	waitBatch(t, a)
	if ok, failed := a.editRunCounts(); ok != 1 || failed != 0 {
		t.Fatalf("重试应只包含上一批的失败图 %d/%d", ok, failed)
	}
	if a.edit.files[1].Output != filepath.Join(output, "商品009_副本.png") {
		t.Fatalf("重试序号发生变化 %s", a.edit.files[1].Output)
	}
	s.EditTogglePick(ctx, 2, false, true)
	s.EditRunBatch(ctx)
	waitBatch(t, a)
	if ok, failed := a.editRunCounts(); ok != 1 || failed != 0 || a.edit.files[2].Status != "ok" {
		t.Fatal("保存所选应只统计本轮")
	}
	if err := s.EditSetSave(ctx, EditSaveDTO{Mode: "custom"}, "relative", ""); err == nil {
		t.Fatal("允许相对目录")
	}
	if err := s.EditSetSave(ctx, EditSaveDTO{Mode: "copy"}, "", "/outside"); err == nil {
		t.Fatal("后缀可以逃出目录")
	}
}

type editConfirmHost struct {
	stubDesktopHost
	confirm func() bool
}

func (h *editConfirmHost) ConfirmAlert(_, _, _ string) bool { return h.confirm() }

func TestImageEditOverwriteChecksActualSelectionAndCrop(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.png")
	editTestImage(t, path, 80, 64)
	original, _ := os.ReadFile(path)
	a, s := batchFixture(t, path)
	s.EditSetField(ctx, "rotateRight", "1")
	if err := s.EditSetSave(ctx, EditSaveDTO{Mode: "overwrite"}, "", ""); err != nil {
		t.Fatal(err)
	}
	a.BindHost(&editConfirmHost{confirm: func() bool { return false }})
	s.EditRunBatch(ctx)
	if a.edit.running {
		t.Fatal("取消确认后仍覆盖")
	}
	a.BindHost(&editConfirmHost{confirm: func() bool {
		s.EditSetField(ctx, "uniformCrop", "false")
		s.EditSetCropBox(ctx, 2, 3, 40, 35)
		return true
	}})
	s.EditRunBatch(ctx)
	if a.edit.running || !strings.Contains(a.edit.notice, "重新确认") {
		t.Fatalf("确认后更改裁剪仍然覆盖 %s", a.edit.notice)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, original) {
		t.Fatal("未经确认修改了原图")
	}
	a.BindHost(&editConfirmHost{confirm: func() bool { return true }})
	s.EditRunBatch(ctx)
	waitBatch(t, a)
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, w, h, err := imageedit.Info(after)
	if err != nil || w != 35 || h != 40 {
		t.Fatalf("覆盖尺寸 %dx%d %v", w, h, err)
	}
	if a.edit.save.Mode != "copy" || imageedit.Enabled(a.editEffOptions()) {
		t.Fatal("覆盖后仍重复应用编辑")
	}
}

func TestImageEditImportUsesVerifiedExtension(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.png")
	editTestImage(t, src, 24, 24)
	data, _ := os.ReadFile(src)
	path, err := writeEditImport(dir, "../坏路径/a.pdf", base64.StdEncoding.EncodeToString(data))
	if err != nil || filepath.Dir(path) != dir || filepath.Ext(path) != ".png" {
		t.Fatalf("粘贴路径 %q %v", path, err)
	}
	if _, err := writeEditImport(dir, "ignore", "SGVsbG8="); err == nil {
		t.Fatal("接受非图片")
	}
}

type batchRunner struct {
	mcpserver.Runner
	seen []mcpserver.Request
}

func (r *batchRunner) Run(_ context.Context, req mcpserver.Request, _ mcpserver.RunHooks) ([]mcpserver.TaskResult, error) {
	r.seen = append(r.seen, req)
	return []mcpserver.TaskResult{{Status: mcpserver.TaskNeedsReview, Error: "E_SEND_UNCERTAIN"}}, nil
}

func TestImageEditGenerationGroupsAndNoRetry(t *testing.T) {
	request := EditGenerationDTO{Mode: "set", Provider: "豆包", Products: []EditProductDTO{{Name: "杯子", Images: []string{"a", "b"}}, {Name: "书", Images: []string{"c"}}}, Count: 3}
	jobs, err := editGenerationJobs(request)
	if err != nil || len(jobs) != 6 || jobs[0].request.Prompt == jobs[1].request.Prompt || !slices.Equal(jobs[3].request.Images, []string{"c"}) {
		t.Fatalf("套图分组 %v %v", jobs, err)
	}
	request.Mode = "reference"
	if _, err := editGenerationJobs(request); err == nil {
		t.Fatal("未添加参考图也能复刻")
	}
	request.Reference = "cover"
	ref, err := editGenerationJobs(request)
	if err != nil || len(ref) != 2 || !slices.Equal(ref[0].request.Images, []string{"a", "b", "cover"}) {
		t.Fatalf("参考图顺序 %v %v", ref, err)
	}
	request.Mode = "remix"
	remix, err := editGenerationJobs(request)
	if err != nil || len(remix) != 3 || !slices.Equal(remix[1].request.Images, []string{"b"}) || remix[1].request.Count != 3 {
		t.Fatalf("拆分独立商品失败 %v %v", remix, err)
	}
	request.Mode = "retouch"
	request.Prompt = "只换背景"
	retouch, err := editGenerationJobs(request)
	if err != nil || len(retouch) != 3 || !slices.Equal(retouch[1].request.Images, []string{"b", "cover"}) || !strings.HasSuffix(retouch[1].request.Prompt, request.Prompt) {
		t.Fatalf("未按原图、背景图顺序提交 %v %v", retouch, err)
	}
	request.Reference = ""
	retouch, err = editGenerationJobs(request)
	if err != nil || !slices.Equal(retouch[2].request.Images, []string{"c"}) {
		t.Fatalf("未指定参考图时只应发送所选原图 %v %v", retouch, err)
	}
	a, s := batchFixture(t)
	runner := &batchRunner{}
	a.edit.commerce.view = EditCommerceDTO{Running: true, Total: len(jobs)}
	a.runEditGenerations(context.Background(), runner, jobs, make(chan struct{}))
	a.flushUIUpdates()
	v := s.GetImageEditState(context.Background()).Commerce
	if len(runner.seen) != 1 || v.Running || v.Done != 1 || len(v.Records) != 1 || v.Message != "需核对" || v.Records[0].Files == nil {
		t.Fatalf("应立即停在待核对的任务 %+v", v)
	}
}

func TestImageEditSizedCropKeepsOutputAfterDragging(t *testing.T) {
	a, _ := batchFixture(t)
	st := &a.edit
	st.srcW, st.srcH = 640, 360
	a.editApplyDims("crop", 1000, 1000, "")
	box, ok := a.editCropBoxFor("image.png")
	if !ok || box != (editCropBox{X: 140, Y: 0, W: 360, H: 360}) || a.editCropAspect() != 1 {
		t.Fatalf("crop to square %+v", box)
	}
	a.editSetCropBox(&editCropBox{X: 360, Y: 20, W: 250, H: 250})
	opts := a.editOptionsFor("image.png")
	if st.dimW != 1000 || st.dimH != 1000 || opts.ResizeWidth != 1000 || opts.CropWidth != 250 {
		t.Fatalf("size lost after manual crop: %+v", opts)
	}
	a.editSaveRecipe("正方形")
	a.editApplyDims("fit", 0, 0, "")
	a.editApplyRecipe(0)
	if st.mode != "crop" || st.dimW != 1000 {
		t.Fatalf("recipe lost target size %+v", st.opts)
	}
	st.srcW, st.srcH = 100, 135
	box, ok = a.editCropBoxFor("next.png")
	if !ok || box.W != box.H || box.X+box.W > 100 || box.Y+box.H > 135 {
		t.Fatalf("bad second crop %+v", box)
	}
}

func TestImageEditImportRetainsPageNumbersAndPreventsOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.png")
	editTestImage(t, path, 21, 14)
	b, _ := os.ReadFile(path)
	for _, expected := range []string{"说明_002.png", "说明_002-1.png"} {
		path, err := writeEditImport(dir, "说明_002", base64.StdEncoding.EncodeToString(b))
		if err != nil || filepath.Base(path) != expected {
			t.Fatalf("output %s expected %s (%v)", path, expected, err)
		}
	}
}

func TestImageEditOverwriteSelectedResetsToCopy(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first.png"), filepath.Join(dir, "second.png")
	editTestImage(t, first, 80, 64)
	editTestImage(t, second, 80, 64)
	original, _ := os.ReadFile(second)
	a, s := batchFixture(t, first, second)
	a.BindHost(&editConfirmHost{confirm: func() bool { return true }})
	s.EditTogglePick(ctx, 0, false, true)
	s.EditSetField(ctx, "rotateRight", "1")
	if err := s.EditSetSave(ctx, EditSaveDTO{Mode: "overwrite"}, "", ""); err != nil {
		t.Fatal(err)
	}
	s.EditRunBatch(ctx)
	waitBatch(t, a)
	one, _ := os.ReadFile(first)
	two, _ := os.ReadFile(second)
	_, w, h, err := imageedit.Info(one)
	if err != nil || w != 64 || h != 80 || !bytes.Equal(original, two) {
		t.Fatalf("覆盖所选时范围或尺寸不正确 %dx%d %v", w, h, err)
	}
	if a.edit.save.Mode != "copy" || imageedit.Enabled(a.editEffOptions()) {
		t.Fatal("覆盖所选后应解除覆盖状态并停止重复应用参数")
	}
}
