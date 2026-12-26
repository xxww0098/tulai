package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/mcpserver"
)

const editKeyCommerce = "imageedit_generation_history"

type EditProductDTO struct {
	Name   string   `json:"name"`
	Images []string `json:"images"`
}
type EditGenerationDTO struct {
	Mode      string           `json:"mode"`
	Provider  string           `json:"provider"`
	Prompt    string           `json:"prompt"`
	Reference string           `json:"reference"`
	Count     int              `json:"count"`
	Products  []EditProductDTO `json:"products"`
}
type EditGenerationRecordDTO struct {
	Name     string         `json:"name"`
	Provider string         `json:"provider"`
	Time     string         `json:"time"`
	Status   string         `json:"status"`
	Detail   string         `json:"detail"`
	Files    []EditAssetDTO `json:"files"`
}
type EditCommerceDTO struct {
	Running bool                      `json:"running"`
	Done    int                       `json:"done"`
	Total   int                       `json:"total"`
	Message string                    `json:"message"`
	Records []EditGenerationRecordDTO `json:"records"`
}
type editCommerceState struct {
	view   EditCommerceDTO
	cancel context.CancelFunc
	done   chan struct{}
}

func emptyCommerce() EditCommerceDTO { return EditCommerceDTO{Records: []EditGenerationRecordDTO{}} }

func (a *App) editCommerceView() EditCommerceDTO {
	view := a.edit.commerce.view
	view.Records = append([]EditGenerationRecordDTO{}, view.Records...)
	for i, r := range view.Records {
		view.Records[i].Files = append([]EditAssetDTO{}, r.Files...)
		for j, f := range r.Files {
			view.Records[i].Files[j].FileURL = a.ensureMedia().FileURLCached(f.Path)
		}
	}
	return view
}

type editGeneration struct {
	name    string
	request mcpserver.Request
}

func editGenerationJobs(in EditGenerationDTO) ([]editGeneration, error) {
	if in.Count < 1 || in.Count > 9 || len(in.Products) < 1 || len(in.Products) > editMaxFiles || len(in.Prompt) > 12000 {
		return nil, errors.New("请检查图片、提示词与生成数量")
	}
	if in.Mode == "reference" && in.Reference == "" {
		return nil, errors.New("请先添加参考图")
	}
	jobs := []editGeneration{}
	shots := []string{"正面主图，简洁干净的棚拍背景", "真实使用场景图", "商品材质与工艺特写", "侧面与结构展示", "极简生活方式图", "俯视平铺构图", "自然光下的近景展示", "包装与产品组合图", "场景陈列全景图"}
	add := func(name, prompt string, paths []string, n int) {
		jobs = append(jobs, editGeneration{name, mcpserver.Request{Provider: in.Provider, Prompt: strings.TrimSpace(prompt + "\n" + in.Prompt), Images: paths, Count: n}})
	}
	for _, group := range in.Products {
		if len(group.Images) == 0 || len(group.Images) > editMaxFiles {
			return nil, errors.New("请为每组商品添加图片")
		}
		if (in.Mode == "set" || in.Mode == "reference") && len(group.Images) > 3 {
			return nil, errors.New("每组商品最多使用 3 张原图")
		}
		switch in.Mode {
		case "remix", "retouch":
			for _, path := range group.Images {
				prompt := "保留商品本身、颜色、材质与全部实物细节，重新设计构图、布光、背景和装饰，输出一张独立电商商品图。"
				if in.Mode == "retouch" {
					prompt = "请只修改以下指定内容，保留原图构图和其余细节，只输出一张处理后的图片。"
				}
				images := []string{path}
				if in.Mode == "retouch" && in.Reference != "" {
					images = append(images, in.Reference)
				}
				add(filepath.Base(path), prompt, images, in.Count)
			}
		case "set":
			for _, shot := range shots[:in.Count] {
				add(group.Name+" · "+strings.Split(shot, "，")[0], "这些参考图展示同一件商品。严格保留外观、配色、图案和比例，按统一的电商视觉风格输出一张独立的"+shot+"。不拼图，不编造商品信息。", group.Images, 1)
			}
		case "reference":
			paths := append(append([]string{}, group.Images...), in.Reference)
			add(group.Name, "最后一张是版式参考，其余图片是商品原图。仅借鉴最后一张的构图、光线、背景与排版，将商品替换为原图中的真实商品，保持商品外观，不带入参考图的品牌、商标或水印。", paths, in.Count)
		default:
			return nil, errors.New("未知改图方式")
		}
		if len(jobs) > editMaxFiles {
			return nil, errors.New("单次最多处理 5000 个任务")
		}
	}
	return jobs, nil
}

func (s *ImageEditService) EditGenerate(ctx context.Context, in EditGenerationDTO) error {
	a := s.app
	if a == nil {
		return errors.New("图来尚未就绪")
	}
	jobs, err := editGenerationJobs(in)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, j := range jobs {
		for _, path := range j.request.Images {
			if seen[path] {
				continue
			}
			seen[path] = true
			if !filepath.IsAbs(path) || !editIsImage(path) {
				return errors.New("请选择本机图片")
			}
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("无法打开 %s", filepath.Base(path))
			}
		}
	}
	runner := mcpRunner{app: a, area: "批处理"}
	prepared, err := runner.Prepare(ctx, jobs[0].request)
	if err != nil {
		return err
	}
	for i := range jobs {
		jobs[i].request.Provider = prepared.Provider
	}
	started, err := callValue(a, ctx, func() bool {
		st := &a.edit.commerce
		if st.view.Running {
			return false
		}
		bg, cancel := context.WithCancel(context.Background())
		st.cancel = cancel
		st.done = make(chan struct{})
		st.view.Running = true
		st.view.Done, st.view.Total = 0, len(jobs)
		st.view.Message = "等待生成"
		a.emit("imageedit")
		go a.runEditGenerations(bg, runner, jobs, st.done)
		return true
	})
	if err != nil {
		return err
	}
	if !started {
		return errors.New("已有改图任务正在处理")
	}
	return nil
}

func (s *ImageEditService) EditStopGeneration(ctx context.Context) {
	if s.app == nil {
		return
	}
	_ = s.app.call(ctx, func() {
		st := &s.app.edit.commerce
		if st.cancel != nil {
			st.cancel()
			st.view.Message = "正在停止"
			s.app.emit("imageedit")
		}
	})
}

func (a *App) runEditGenerations(ctx context.Context, runner mcpserver.Runner, jobs []editGeneration, done chan struct{}) {
	defer close(done)
	message := "已完成"
	for i, job := range jobs {
		if ctx.Err() != nil {
			message = "已停止"
			break
		}
		a.postUI(func() { a.edit.commerce.view.Message = "正在处理 " + job.name; a.emit("imageedit") })
		results, err := runner.Run(ctx, job.request, mcpserver.RunHooks{})
		record := editGenerationRecord(job, results, err)
		a.postUI(func() {
			v := &a.edit.commerce.view
			v.Done = i + 1
			v.Records = append([]EditGenerationRecordDTO{record}, v.Records...)
			if len(v.Records) > 100 {
				v.Records = v.Records[:100]
			}
			if a.store != nil {
				a.store.Set(editKeyCommerce, editJSON(v.Records))
			}
			a.emit("imageedit")
		})
		// An uncertain send must never be retried or masked by the next job.
		if record.Status != "已完成" {
			message = record.Status
			break
		}
	}
	if ctx.Err() != nil && message != "需核对" {
		message = "已停止"
	}
	a.postUI(func() {
		st := &a.edit.commerce
		st.view.Running = false
		st.view.Message = message
		if st.cancel != nil {
			st.cancel()
			st.cancel = nil
		}
		a.emit("imageedit")
	})
}

func editGenerationRecord(job editGeneration, results []mcpserver.TaskResult, err error) EditGenerationRecordDTO {
	r := EditGenerationRecordDTO{Name: job.name, Time: time.Now().Format("01-02 15:04"), Provider: job.request.Provider, Status: "已完成", Files: []EditAssetDTO{}}
	if err != nil {
		r.Status = "生成失败"
		r.Detail = err.Error()
	}
	for _, res := range results {
		for _, path := range res.Results {
			r.Files = append(r.Files, EditAssetDTO{Path: path, Name: filepath.Base(path), Folder: filepath.Dir(path)})
		}
		if res.Status == mcpserver.TaskNeedsReview {
			r.Status = "需核对"
			r.Detail = "发送状态未确认，请先检查原账号网页。" + res.Error
		} else if res.Status != mcpserver.TaskSucceeded && r.Status != "需核对" {
			r.Status = "生成失败"
			if res.Error != "" {
				r.Detail = res.Error
			}
		}
	}
	if len(r.Files) == 0 && r.Status == "已完成" {
		r.Status = "生成失败"
		r.Detail = "没有收到结果图片"
	}
	return r
}

func (a *App) loadEditHistory() {
	if a.store == nil {
		return
	}
	var records []EditGenerationRecordDTO
	if json.Unmarshal([]byte(a.store.Get(editKeyCommerce)), &records) == nil {
		a.edit.commerce.view.Records = records[:min(100, len(records))]
	}
}

func (a *App) stopEditForShutdown() {
	pending, _ := callValue(a, context.Background(), func() []chan struct{} {
		a.editRequestCancel()
		a.edit.stopPreview()
		if a.edit.commerce.cancel != nil {
			a.edit.commerce.cancel()
		}
		return []chan struct{}{a.edit.runDone, a.edit.commerce.done}
	})
	for _, done := range pending {
		if done != nil {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
			}
		}
	}
}
