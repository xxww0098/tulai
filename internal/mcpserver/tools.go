package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/xxww0098/tulai/internal/images"
)

// Request limits and wait bounds.
const (
	MaxCount        = 10
	defaultWait     = 50 * time.Second
	maxWait         = 10 * time.Minute
	previewBox      = 1024
	maxPreviews     = 4
	defaultListSize = 20
)

const serverInstructions = `图来 (tulai) generates images through the user's logged-in web accounts (豆包 Doubao, 千问 Qianwen, 千问国际 Qwen Intl, Gemini, 即梦 Jimeng) inside the tulai desktop app.

Workflow:
1. Optionally call list_providers to see which providers have logged-in accounts and which ratios/resolutions they accept.
2. Call generate_image with a prompt and/or up to 6 reference images (absolute local paths or base64 data). All images are uploaded together as references for each generation.
3. Generation usually takes 30 seconds to a few minutes. If the returned state is queued, waiting or running, call get_generation with the id until the state is succeeded, partial, failed or canceled.
4. Results are local file paths of the saved images. Set returnImages to true to also receive downscaled previews.

Requests run one at a time and wait for any batch the user started in the tulai workbench. A needs_review task means tulai could not confirm the provider received the prompt; it is never resent automatically, so ask the user before submitting again.`

type generateInput struct {
	Prompt       string       `json:"prompt,omitempty" jsonschema:"Full prompt text sent to the provider as-is. Required unless images are given."`
	Images       []ImageInput `json:"images,omitempty" jsonschema:"Reference images uploaded together with the prompt (at most 6)."`
	Provider     string       `json:"provider,omitempty" jsonschema:"Provider id or name from list_providers, e.g. doubao, qianwen, qwen_intl, gemini, jimeng. Defaults to the provider selected in the tulai workbench."`
	Count        int          `json:"count,omitempty" jsonschema:"How many separate generations to run with the same input (1-10, default 1)."`
	Ratio        string       `json:"ratio,omitempty" jsonschema:"Output aspect ratio such as 1:1, 3:4 or 16:9. Must be one of the provider's ratios. Defaults to the workbench setting."`
	Resolution   string       `json:"resolution,omitempty" jsonschema:"Output resolution such as 2K or 4K. Must be one of the provider's resolutions. Defaults to the workbench setting."`
	WaitSeconds  *int         `json:"waitSeconds,omitempty" jsonschema:"Seconds to wait for completion before returning (0-600, default 50). Use 0 to return immediately."`
	ReturnImages bool         `json:"returnImages,omitempty" jsonschema:"Also return downscaled JPEG previews of saved results (at most 4)."`
}

type getInput struct {
	ID           string `json:"id" jsonschema:"Generation id returned by generate_image."`
	WaitSeconds  *int   `json:"waitSeconds,omitempty" jsonschema:"Seconds to wait for completion before returning (0-600, default 50)."`
	ReturnImages bool   `json:"returnImages,omitempty" jsonschema:"Also return downscaled JPEG previews of saved results (at most 4)."`
}

type idInput struct {
	ID string `json:"id" jsonschema:"Generation id returned by generate_image."`
}

type listInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"Maximum number of recent generations to return (default 20)."`
}

type providersOutput struct {
	Providers []ProviderInfo `json:"providers"`
}

type generationsOutput struct {
	Generations []JobView `json:"generations"`
}

func (s *Service) newMCPServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "tulai", Title: "图来", Version: s.version}, &mcp.ServerOptions{
		Instructions: serverInstructions,
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_providers",
		Description: "List image providers configured in tulai, their logged-in account counts, and the output ratios and resolutions each accepts.",
		Annotations: &mcp.ToolAnnotations{Title: "List providers", ReadOnlyHint: true},
	}, s.listProviders)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "generate_image",
		Description: "Generate images from a prompt and optional reference images using the user's provider accounts in tulai. Returns a generation id and, if it finishes within waitSeconds, the saved image paths.",
		Annotations: &mcp.ToolAnnotations{Title: "Generate image", OpenWorldHint: new(true)},
	}, s.generateImage)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_generation",
		Description: "Get the state and saved image paths of a generation, optionally waiting for it to finish.",
		Annotations: &mcp.ToolAnnotations{Title: "Get generation", ReadOnlyHint: true},
	}, s.getGeneration)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "cancel_generation",
		Description: "Cancel a queued or running generation. Images already saved are kept.",
		Annotations: &mcp.ToolAnnotations{Title: "Cancel generation", IdempotentHint: true},
	}, s.cancelGeneration)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_generations",
		Description: "List recent generations submitted through MCP since tulai started, newest first.",
		Annotations: &mcp.ToolAnnotations{Title: "List generations", ReadOnlyHint: true},
	}, s.listGenerations)
	return server
}

func (s *Service) listProviders(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, providersOutput, error) {
	providers, err := s.runner.Providers(ctx)
	if err != nil {
		return nil, providersOutput{}, err
	}
	if providers == nil {
		providers = []ProviderInfo{}
	}
	return nil, providersOutput{Providers: providers}, nil
}

func (s *Service) generateImage(ctx context.Context, _ *mcp.CallToolRequest, in generateInput) (*mcp.CallToolResult, JobView, error) {
	req := Request{
		Provider:   strings.TrimSpace(in.Provider),
		Prompt:     strings.TrimSpace(in.Prompt),
		Count:      in.Count,
		Ratio:      strings.TrimSpace(in.Ratio),
		Resolution: strings.TrimSpace(in.Resolution),
	}
	if req.Count == 0 {
		req.Count = 1
	}
	if req.Count < 1 || req.Count > MaxCount {
		return nil, JobView{}, fmt.Errorf("count 必须在 1 到 %d 之间", MaxCount)
	}
	if req.Prompt == "" && len(in.Images) == 0 {
		return nil, JobView{}, errors.New("prompt 与 images 至少填一个")
	}
	if len(in.Images) > MaxImages {
		return nil, JobView{}, fmt.Errorf("一次最多传入 %d 张参考图（当前 %d 张）", MaxImages, len(in.Images))
	}
	wait, err := waitDuration(in.WaitSeconds)
	if err != nil {
		return nil, JobView{}, err
	}
	id := newJobID()
	dir := filepath.Join(s.inboxDir, id)
	paths, err := stageImages(dir, in.Images)
	if err != nil {
		removeDir(dir)
		return nil, JobView{}, err
	}
	req.Images = paths
	prepared, err := s.runner.Prepare(ctx, req)
	if err != nil {
		removeDir(dir)
		return nil, JobView{}, err
	}
	j := s.jobs.submit(id, prepared, dir)
	s.jobs.wait(ctx, j, wait)
	return s.jobResult(j, in.ReturnImages)
}

func (s *Service) getGeneration(ctx context.Context, _ *mcp.CallToolRequest, in getInput) (*mcp.CallToolResult, JobView, error) {
	j, ok := s.jobs.get(strings.TrimSpace(in.ID))
	if !ok {
		return nil, JobView{}, fmt.Errorf("找不到请求 %s（图来重启后不保留 MCP 请求记录，已保存的图片仍在输出目录）", in.ID)
	}
	wait, err := waitDuration(in.WaitSeconds)
	if err != nil {
		return nil, JobView{}, err
	}
	s.jobs.wait(ctx, j, wait)
	return s.jobResult(j, in.ReturnImages)
}

func (s *Service) cancelGeneration(_ context.Context, _ *mcp.CallToolRequest, in idInput) (*mcp.CallToolResult, JobView, error) {
	j, err := s.jobs.cancelJob(strings.TrimSpace(in.ID))
	if err != nil {
		return nil, JobView{}, err
	}
	// Give a running engine a moment to settle so the reply usually shows the final state.
	s.jobs.wait(context.Background(), j, 3*time.Second)
	return nil, s.jobs.view(j), nil
}

func (s *Service) listGenerations(_ context.Context, _ *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, generationsOutput, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = defaultListSize
	}
	return nil, generationsOutput{Generations: s.jobs.recent(min(limit, keepFinished))}, nil
}

func (s *Service) jobResult(j *job, withImages bool) (*mcp.CallToolResult, JobView, error) {
	view := s.jobs.view(j)
	if !withImages || len(view.Results) == 0 {
		return nil, view, nil
	}
	text, err := json.Marshal(view)
	if err != nil {
		return nil, view, err
	}
	content := []mcp.Content{&mcp.TextContent{Text: string(text)}}
	for _, path := range view.Results[:min(len(view.Results), maxPreviews)] {
		if data, err := previewJPEG(path); err == nil {
			content = append(content, &mcp.ImageContent{Data: data, MIMEType: "image/jpeg"})
		}
	}
	return &mcp.CallToolResult{Content: content}, view, nil
}

func previewJPEG(path string) ([]byte, error) {
	img, err := images.Thumb(path, previewBox)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func waitDuration(seconds *int) (time.Duration, error) {
	if seconds == nil {
		return defaultWait, nil
	}
	d := time.Duration(*seconds) * time.Second
	if d < 0 || d > maxWait {
		return 0, fmt.Errorf("waitSeconds 必须在 0 到 %d 之间", int(maxWait/time.Second))
	}
	return d, nil
}
