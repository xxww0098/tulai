package mcpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func testPNG(t *testing.T, side int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestStageImagesAcceptsPathsBase64AndDataURLs(t *testing.T) {
	dir := t.TempDir()
	data := testPNG(t, 8)
	src := filepath.Join(dir, "原图:a.png")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString(data)
	inbox := filepath.Join(dir, "inbox")
	paths, err := stageImages(inbox, []ImageInput{
		{Path: src},
		{Data: b64},
		{Data: "data:image/png;base64," + b64},
		{Data: base64.RawURLEncoding.EncodeToString(data)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 4 {
		t.Fatalf("paths = %v", paths)
	}
	if got := filepath.Base(paths[0]); got != "01-原图_a.png" {
		t.Fatalf("staged name = %q", got)
	}
	for _, p := range paths {
		if filepath.Dir(p) != inbox {
			t.Fatalf("%s not staged under inbox", p)
		}
		got, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("staged %s differs: %v", p, err)
		}
	}
}

func TestStageImagesRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "note.png")
	if err := os.WriteFile(text, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string][]ImageInput{
		"relative path": {{Path: "a.png"}},
		"both fields":   {{Path: text, Data: "AAAA"}},
		"empty":         {{}},
		"not image":     {{Path: text}},
		"bad base64":    {{Data: "@@@"}},
		"directory":     {{Path: dir}},
		"too many":      make([]ImageInput, MaxImages+1),
	}
	for name, inputs := range cases {
		if _, err := stageImages(filepath.Join(dir, "inbox-"+strings.ReplaceAll(name, " ", "-")), inputs); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestOutcomeClassifiesTaskResults(t *testing.T) {
	ok := TaskResult{Status: TaskSucceeded}
	bad := TaskResult{Status: TaskFailed, Error: "审核未通过"}
	cases := []struct {
		name     string
		canceled bool
		items    []TaskResult
		err      error
		want     JobState
		wantErr  string
	}{
		{"all ok", false, []TaskResult{ok, ok}, nil, JobSucceeded, ""},
		{"partial", false, []TaskResult{ok, bad}, nil, JobPartial, "审核未通过"},
		{"canceled", true, []TaskResult{bad}, context.Canceled, JobCanceled, "已取消"},
		{"run error", false, nil, errors.New("没有账号"), JobFailed, "没有账号"},
		{"task error", false, []TaskResult{bad}, nil, JobFailed, "审核未通过"},
		{"nothing", false, nil, nil, JobFailed, "没有生成任何图片"},
		{"stopped in app", false, []TaskResult{{Status: TaskSkipped}, {Status: TaskSkipped}}, nil, JobCanceled, "已在图来里停止"},
	}
	for _, c := range cases {
		state, msg := outcome(c.canceled, c.items, c.err)
		if state != c.want || msg != c.wantErr {
			t.Errorf("%s: got (%s, %q), want (%s, %q)", c.name, state, msg, c.want, c.wantErr)
		}
	}
}

// fakeRunner records requests and blocks each Run until release is closed (if set).
type fakeRunner struct {
	mu       sync.Mutex
	prepared []Request
	ran      []Request
	release  chan struct{}
	started  chan string
	result   func(Request) ([]TaskResult, error)
}

func (f *fakeRunner) Providers(context.Context) ([]ProviderInfo, error) {
	return []ProviderInfo{{ID: "doubao", Name: "豆包", Default: true, Accounts: 1, LoggedIn: 1, Ratios: []string{"1:1"}, Resolutions: []string{}}}, nil
}

func (f *fakeRunner) Prepare(_ context.Context, req Request) (Request, error) {
	if req.Provider == "bogus" {
		return req, errors.New("未知服务商")
	}
	if req.Provider == "" {
		req.Provider = "豆包"
	}
	f.mu.Lock()
	f.prepared = append(f.prepared, req)
	f.mu.Unlock()
	return req, nil
}

func (f *fakeRunner) Run(ctx context.Context, req Request, hooks RunHooks) ([]TaskResult, error) {
	for _, p := range req.Images {
		if _, err := os.Stat(p); err != nil {
			return nil, err
		}
	}
	hooks.OnStart()
	f.mu.Lock()
	f.ran = append(f.ran, req)
	f.mu.Unlock()
	if f.started != nil {
		f.started <- req.Prompt
	}
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return []TaskResult{{Index: 1, Status: TaskSkipped, Results: []string{}}}, ctx.Err()
		}
	}
	if f.result != nil {
		return f.result(req)
	}
	return []TaskResult{{Index: 1, Status: TaskSucceeded, Results: []string{"/out/a.png"}}}, nil
}

func TestQueueRunsInOrderAndCancelsQueuedJobs(t *testing.T) {
	runner := &fakeRunner{release: make(chan struct{}), started: make(chan string, 4)}
	q := newJobQueue(runner)
	first := q.submit("gen_1", Request{Provider: "豆包", Prompt: "one", Count: 1}, "")
	second := q.submit("gen_2", Request{Provider: "豆包", Prompt: "two", Count: 1}, "")
	third := q.submit("gen_3", Request{Provider: "豆包", Prompt: "three", Count: 1}, "")
	if got := <-runner.started; got != "one" {
		t.Fatalf("first run = %q", got)
	}
	if v := q.view(first); v.State != JobRunning {
		t.Fatalf("first state = %s", v.State)
	}
	if v := q.view(third); v.State != JobQueued || v.QueuePosition != 2 {
		t.Fatalf("third = %+v", v)
	}
	if _, err := q.cancelJob("gen_2"); err != nil {
		t.Fatal(err)
	}
	if v := q.view(second); v.State != JobCanceled || v.FinishedAt == "" {
		t.Fatalf("second after cancel = %+v", v)
	}
	close(runner.release)
	q.wait(context.Background(), third, 5*time.Second)
	if v := q.view(third); v.State != JobSucceeded || len(v.Results) != 1 {
		t.Fatalf("third = %+v", v)
	}
	if err := q.waitIdle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.ran) != 2 || runner.ran[1].Prompt != "three" {
		t.Fatalf("ran = %+v", runner.ran)
	}
}

func TestCancelAllStopsRunningJobAndRemovesInbox(t *testing.T) {
	runner := &fakeRunner{release: make(chan struct{}), started: make(chan string, 1)}
	q := newJobQueue(runner)
	inbox := t.TempDir()
	running := q.submit("gen_a", Request{Provider: "豆包", Prompt: "a", Count: 1}, inbox)
	queued := q.submit("gen_b", Request{Provider: "豆包", Prompt: "b", Count: 1}, "")
	<-runner.started
	q.cancelAll()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := q.waitIdle(ctx); err != nil {
		t.Fatal(err)
	}
	if v := q.view(running); v.State != JobCanceled {
		t.Fatalf("running = %+v", v)
	}
	if v := q.view(queued); v.State != JobCanceled || v.Error != "MCP 服务已关闭" {
		t.Fatalf("queued = %+v", v)
	}
	if _, err := os.Stat(inbox); !os.IsNotExist(err) {
		t.Fatalf("inbox should be removed, stat err = %v", err)
	}
}

type bearer struct {
	token string
	base  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(r)
}

func TestMCPEndToEndGenerateWithInlineImage(t *testing.T) {
	dir := t.TempDir()
	result := filepath.Join(dir, "result.png")
	if err := os.WriteFile(result, testPNG(t, 64), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{result: func(req Request) ([]TaskResult, error) {
		if len(req.Images) != 1 || req.Count != 2 || req.Ratio != "1:1" {
			return nil, errors.New("unexpected request")
		}
		return []TaskResult{
			{Index: 1, Status: TaskSucceeded, Results: []string{result}},
			{Index: 2, Status: TaskSucceeded, Results: []string{result}},
		}, nil
	}}
	inbox := filepath.Join(dir, "inbox")
	svc := New(runner, inbox, "test")
	token := NewToken()
	ts := httptest.NewServer(svc.Handler(token))
	defer ts.Close()

	// Missing or wrong token is rejected before reaching MCP.
	resp, err := http.Post(ts.URL+EndpointPath, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token status = %d", resp.StatusCode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   ts.URL + EndpointPath,
		HTTPClient: &http.Client{Transport: bearer{token: token, base: http.DefaultTransport}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"list_providers", "generate_image", "get_generation", "cancel_generation", "list_generations"} {
		if !names[want] {
			t.Fatalf("missing tool %s in %v", want, names)
		}
	}

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "generate_image",
		Arguments: map[string]any{
			"prompt":       "海边的猫",
			"images":       []map[string]any{{"data": base64.StdEncoding.EncodeToString(testPNG(t, 8))}},
			"count":        2,
			"ratio":        "1:1",
			"waitSeconds":  10,
			"returnImages": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	var view JobView
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view.State != JobSucceeded || len(view.Results) != 2 || view.Provider != "豆包" || view.ImageCount != 1 {
		t.Fatalf("view = %+v", view)
	}
	images := 0
	for _, c := range res.Content {
		if img, ok := c.(*mcp.ImageContent); ok && img.MIMEType == "image/jpeg" && len(img.Data) > 0 {
			images++
		}
	}
	if images != 2 {
		t.Fatalf("preview images = %d", images)
	}
	if entries, _ := os.ReadDir(inbox); len(entries) != 0 {
		t.Fatalf("inbox should be cleaned after the job, has %d entries", len(entries))
	}

	// Validation errors come back as tool errors, not protocol errors.
	bad, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "generate_image", Arguments: map[string]any{"prompt": "x", "provider": "bogus"}})
	if err != nil {
		t.Fatal(err)
	}
	if !bad.IsError {
		t.Fatal("unknown provider should be a tool error")
	}

	got, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_generation", Arguments: map[string]any{"id": view.ID, "waitSeconds": 0}})
	if err != nil || got.IsError {
		t.Fatalf("get_generation err=%v res=%+v", err, got)
	}
	list, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_generations"})
	if err != nil || list.IsError {
		t.Fatalf("list_generations err=%v res=%+v", err, list)
	}
}

func TestServiceStartStopOnLoopback(t *testing.T) {
	svc := New(&fakeRunner{}, t.TempDir(), "test")
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	if err := svc.Start(port, "short"); err == nil {
		t.Fatal("short token should be rejected")
	}
	if err := svc.Start(port, NewToken()); err != nil {
		t.Fatal(err)
	}
	if !svc.Running() || !strings.HasPrefix(svc.Addr(), "127.0.0.1:") {
		t.Fatalf("running=%v addr=%q", svc.Running(), svc.Addr())
	}
	svc.Stop()
	if svc.Running() {
		t.Fatal("still running after Stop")
	}
}
