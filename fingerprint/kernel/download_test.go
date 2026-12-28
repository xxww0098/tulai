package kernel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makePayload(t *testing.T, n int) []byte {
	t.Helper()
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	return buf
}

func parseRangeReq(r *http.Request, total int64) (int64, int64, bool) {
	hdr := r.Header.Get("Range")
	rest, ok := strings.CutPrefix(hdr, "bytes=")
	if !ok {
		return 0, 0, false
	}
	s, e, ok := strings.Cut(rest, "-")
	if !ok {
		return 0, 0, false
	}
	start, err1 := strconv.ParseInt(s, 10, 64)
	end, err2 := strconv.ParseInt(e, 10, 64)
	if err1 != nil || err2 != nil || start < 0 || end < start {
		return 0, 0, false
	}
	if end >= total {
		end = total - 1
	}
	return start, end, true
}

func makeRangeResp(req *http.Request, payload []byte, start, end int64, chunkSize int, delay time.Duration, failAt int64) *http.Response {
	slice := payload[start : end+1]
	pr, pw := io.Pipe()
	go func() {
		var off int64
		for off < int64(len(slice)) {
			if delay > 0 {
				t := time.NewTimer(delay)
				select {
				case <-t.C:
				case <-req.Context().Done():
					t.Stop()
					_ = pw.CloseWithError(req.Context().Err())
					return
				}
			}
			if failAt >= 0 && off >= failAt {
				_ = pw.CloseWithError(errors.New("simulated connection reset"))
				return
			}
			next := min(int64(len(slice)), off+int64(chunkSize))
			if _, err := pw.Write(slice[off:next]); err != nil {
				return
			}
			off = next
		}
		_ = pw.Close()
	}()
	h := make(http.Header)
	h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
	h.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	return &http.Response{
		StatusCode:    http.StatusPartialContent,
		Status:        "206 Partial Content",
		Header:        h,
		ContentLength: end - start + 1,
		Body:          pr,
		Request:       req,
	}
}

func makeFullResp(req *http.Request, payload []byte, chunkSize int, delay time.Duration, failAt int64, unknownLen bool) *http.Response {
	pr, pw := io.Pipe()
	go func() {
		var off int64
		for off < int64(len(payload)) {
			if delay > 0 {
				t := time.NewTimer(delay)
				select {
				case <-t.C:
				case <-req.Context().Done():
					t.Stop()
					_ = pw.CloseWithError(req.Context().Err())
					return
				}
			}
			if failAt >= 0 && off >= failAt {
				_ = pw.CloseWithError(errors.New("simulated 200 drop"))
				return
			}
			next := min(int64(len(payload)), off+int64(chunkSize))
			if _, err := pw.Write(payload[off:next]); err != nil {
				return
			}
			off = next
		}
		_ = pw.Close()
	}()
	cl := int64(len(payload))
	h := make(http.Header)
	if unknownLen {
		cl = -1
	} else {
		h.Set("Content-Length", strconv.FormatInt(cl, 10))
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		Status:        "200 OK",
		Header:        h,
		ContentLength: cl,
		Body:          pr,
		Request:       req,
	}
}

func makeStatusResp(req *http.Request, code int, body string, headers map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode:    code,
		Status:        fmt.Sprintf("%d %s", code, http.StatusText(code)),
		Header:        h,
		ContentLength: int64(len(body)),
		Body:          io.NopCloser(strings.NewReader(body)),
		Request:       req,
	}
}

func testDownloadClient(rt http.RoundTripper) *http.Client {
	return &http.Client{
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("重定向过多")
			}
			for _, prev := range via {
				if strings.EqualFold(prev.URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
					return errInsecureRedir
				}
			}
			return nil
		},
	}
}

func TestDownloadKernelPicksFastRangeMirrorAndAssemblesInOrder(t *testing.T) {
	payload := makePayload(t, 200*1024+137)
	var slowHits, fastHits atomic.Int32
	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		start, end, _ := parseRangeReq(r, int64(len(payload)))
		switch r.URL.String() {
		case "https://slow.test/kernel.zip":
			slowHits.Add(1)
			return makeRangeResp(r, payload, start, end, 1024, 25*time.Millisecond, -1), nil
		case "https://fast.test/kernel.zip":
			fastHits.Add(1)
			return makeRangeResp(r, payload, start, end, 8192, 0, -1), nil
		default:
			return nil, fmt.Errorf("unexpected url: %s", r.URL)
		}
	}))

	dest := filepath.Join(t.TempDir(), "kernel.zip")
	var mu sync.Mutex
	var events [][2]int64
	opts := defaultKernelDownloadOptions()
	opts.probeBytes = 16 << 10
	opts.chunkSize = 32 << 10
	opts.concurrency = 4
	opts.client = client
	opts.onProgress = func(done, total int64) {
		mu.Lock()
		events = append(events, [2]int64{done, total})
		mu.Unlock()
	}

	err := downloadArchiveWithOptions(t.Context(), []string{"https://slow.test/kernel.zip", "https://fast.test/kernel.zip"}, dest, opts)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded bytes mismatch: err=%v len=%d want=%d", err, len(got), len(payload))
	}
	if slowHits.Load() != 1 {
		t.Fatalf("slow mirror hit %d times, want 1", slowHits.Load())
	}
	if fastHits.Load() < 2 {
		t.Fatalf("fast mirror hit %d times, want >= 2", fastHits.Load())
	}
	last := events[len(events)-1]
	if last != [2]int64{int64(len(payload)), int64(len(payload))} {
		t.Fatalf("last progress = %v, want %d/%d", last, len(payload), len(payload))
	}
	for i := 1; i < len(events); i++ {
		if events[i][0] < events[i-1][0] {
			t.Fatalf("non-monotonic progress: %v -> %v", events[i-1], events[i])
		}
	}
}

func TestDownloadKernelStreams200AndResumesVia206OnDrop(t *testing.T) {
	payload := makePayload(t, 128*1024+55)
	var fallbackUsed atomic.Bool
	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == "https://ghproxy.test/kernel.zip" {
			return makeFullResp(r, payload, 8192, 0, 48*1024, false), nil
		}
		if r.URL.String() == "https://fallback.test/kernel.zip" {
			start, end, _ := parseRangeReq(r, int64(len(payload)))
			if start == 0 {
				return makeRangeResp(r, payload, start, end, 2048, 30*time.Millisecond, -1), nil
			}
			fallbackUsed.Store(true)
			return makeRangeResp(r, payload, start, end, 8192, 0, -1), nil
		}
		return nil, fmt.Errorf("unexpected url: %s", r.URL)
	}))

	dest := filepath.Join(t.TempDir(), "kernel.zip")
	opts := defaultKernelDownloadOptions()
	opts.probeBytes = 16 << 10
	opts.chunkSize = 32 << 10
	opts.concurrency = 3
	opts.probeGrace = 0
	opts.client = client
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://ghproxy.test/kernel.zip", "https://fallback.test/kernel.zip"}, dest, opts); err != nil {
		t.Fatal(err)
	}
	if !fallbackUsed.Load() {
		t.Fatal("expected 206 fallback to resume after 200 stream drop")
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("bytes mismatch: err=%v len=%d", err, len(got))
	}
}

func TestDownloadKernelProbeGracePrefers206Over200(t *testing.T) {
	payload := makePayload(t, 128*1024)
	var rangeChunkHits atomic.Int32
	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == "https://full200.test/kernel.zip" {
			return makeFullResp(r, payload, 8192, 0, -1, false), nil
		}
		if r.URL.String() == "https://range206.test/kernel.zip" {
			start, end, _ := parseRangeReq(r, int64(len(payload)))
			if start > 0 {
				rangeChunkHits.Add(1)
			}
			return makeRangeResp(r, payload, start, end, 8192, 20*time.Millisecond, -1), nil
		}
		return nil, fmt.Errorf("unexpected url: %s", r.URL)
	}))

	dest := filepath.Join(t.TempDir(), "kernel.zip")
	opts := defaultKernelDownloadOptions()
	opts.probeBytes = 16 << 10
	opts.chunkSize = 32 << 10
	opts.concurrency = 2
	opts.probeGrace = 500 * time.Millisecond
	opts.client = client
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://full200.test/kernel.zip", "https://range206.test/kernel.zip"}, dest, opts); err != nil {
		t.Fatal(err)
	}
	if rangeChunkHits.Load() == 0 {
		t.Fatal("probeGrace did not prefer 206 Range mirror over earlier 200 OK mirror")
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("bytes mismatch: err=%v", err)
	}
}

func TestDownloadKernelPromotesHealthyBackupAfterPrimaryFails(t *testing.T) {
	payload := makePayload(t, 6*32*1024)
	var primaryHits, backupHits atomic.Int32
	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		start, end, _ := parseRangeReq(r, int64(len(payload)))
		if r.URL.String() == "https://primary.test/kernel.zip" {
			primaryHits.Add(1)
			if start == 0 {
				return makeRangeResp(r, payload, start, end, 8192, 0, -1), nil
			}
			return makeStatusResp(r, http.StatusServiceUnavailable, "", nil), nil
		}
		if r.URL.String() == "https://backup.test/kernel.zip" {
			backupHits.Add(1)
			var d time.Duration
			if start == 0 {
				d = 25 * time.Millisecond
			}
			return makeRangeResp(r, payload, start, end, 8192, d, -1), nil
		}
		return nil, fmt.Errorf("unexpected url: %s", r.URL)
	}))

	dest := filepath.Join(t.TempDir(), "kernel.zip")
	opts := defaultKernelDownloadOptions()
	opts.probeBytes = 16 << 10
	opts.chunkSize = 32 << 10
	opts.concurrency = 1
	opts.retryDelay = 0
	opts.client = client
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://primary.test/kernel.zip", "https://backup.test/kernel.zip"}, dest, opts); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, payload) {
		t.Fatal("bytes mismatch")
	}
	if primaryHits.Load() != 2 {
		t.Fatalf("primary hit %d times, want 2 (1 probe + 1 failed chunk)", primaryHits.Load())
	}
	if backupHits.Load() < 5 {
		t.Fatalf("backup hit %d times, want >= 5", backupHits.Load())
	}
}

func TestDownloadKernelRetriesProvenMirrorWithoutBlockingOnDeadRoutes(t *testing.T) {
	payload := makePayload(t, 96*1024)
	var deadHits, mirrorChunkTries atomic.Int32
	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == "https://dead.test/kernel.zip" {
			deadHits.Add(1)
			return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: context.DeadlineExceeded}
		}
		start, end, _ := parseRangeReq(r, int64(len(payload)))
		if start > 0 && mirrorChunkTries.Add(1) == 1 {
			return nil, errors.New("connection reset by peer")
		}
		return makeRangeResp(r, payload, start, end, 8192, 0, -1), nil
	}))

	dest := filepath.Join(t.TempDir(), "kernel.zip")
	opts := defaultKernelDownloadOptions()
	opts.probeBytes = 16 << 10
	opts.chunkSize = 32 << 10
	opts.concurrency = 1
	opts.failCooldown = time.Minute
	opts.retryDelay = 0
	opts.client = client
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://mirror.test/kernel.zip", "https://dead.test/kernel.zip"}, dest, opts); err != nil {
		t.Fatal(err)
	}
	if deadHits.Load() != 1 {
		t.Fatalf("dead route hit %d times, want 1", deadHits.Load())
	}
	if mirrorChunkTries.Load() < 2 {
		t.Fatalf("expected mirror retry, tries=%d", mirrorChunkTries.Load())
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, payload) {
		t.Fatal("bytes mismatch")
	}
}

func TestDownloadKernelCachesHTTPSRedirectRefreshesOn403AndBlocksDowngrade(t *testing.T) {
	payload := makePayload(t, 96*1024)
	var mu sync.Mutex
	var seen []string
	expired := false

	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		seen = append(seen, r.URL.String())
		mu.Unlock()
		switch r.URL.String() {
		case "https://origin.test/kernel.zip":
			start, _, _ := parseRangeReq(r, int64(len(payload)))
			loc := "https://cdn.test/expired"
			if start > 0 {
				loc = "https://cdn.test/fresh"
			}
			return makeStatusResp(r, http.StatusFound, "", map[string]string{"Location": loc}), nil
		case "https://cdn.test/expired":
			start, end, _ := parseRangeReq(r, int64(len(payload)))
			if start > 0 {
				mu.Lock()
				if !expired {
					expired = true
					mu.Unlock()
					return makeStatusResp(r, http.StatusForbidden, "", nil), nil
				}
				mu.Unlock()
			}
			return makeRangeResp(r, payload, start, end, 8192, 0, -1), nil
		case "https://cdn.test/fresh":
			start, end, _ := parseRangeReq(r, int64(len(payload)))
			return makeRangeResp(r, payload, start, end, 8192, 0, -1), nil
		default:
			return nil, fmt.Errorf("unexpected url: %s", r.URL)
		}
	}))

	dest := filepath.Join(t.TempDir(), "kernel.zip")
	opts := defaultKernelDownloadOptions()
	opts.probeBytes = 16 << 10
	opts.chunkSize = 32 << 10
	opts.concurrency = 1
	opts.retryDelay = 0
	opts.client = client
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://origin.test/kernel.zip"}, dest, opts); err != nil {
		t.Fatal(err)
	}
	wantSeen := []string{
		"https://origin.test/kernel.zip",
		"https://cdn.test/expired",
		"https://cdn.test/expired",
		"https://origin.test/kernel.zip",
		"https://cdn.test/fresh",
		"https://cdn.test/fresh",
		"https://cdn.test/fresh",
	}
	if !equalStringSlice(seen, wantSeen) {
		t.Fatalf("seen = %v, want %v", seen, wantSeen)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, payload) {
		t.Fatal("bytes mismatch")
	}

	if gotURL := reusableRedirectURL("https://origin.test/kernel.zip", "http://insecure.test/kernel.zip"); gotURL != "" {
		t.Fatalf("reusableRedirectURL allowed HTTPS->HTTP downgrade: %q", gotURL)
	}

	downgradeClient := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return makeStatusResp(r, http.StatusFound, "", map[string]string{"Location": "http://insecure.test/kernel.zip"}), nil
	}))
	opts.client = downgradeClient
	dest2 := filepath.Join(t.TempDir(), "downgrade.zip")
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://origin.test/kernel.zip"}, dest2, opts); err == nil || !strings.Contains(err.Error(), "拒绝不安全的重定向") {
		t.Fatalf("expected insecure redirect rejection, got %v", err)
	}
}

func TestDownloadKernelFailsOverSlowTarpitMirrorOnPartTimeout(t *testing.T) {
	payload := makePayload(t, 64*1024)
	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		start, end, _ := parseRangeReq(r, int64(len(payload)))
		if r.URL.String() == "https://tarpit.test/kernel.zip" {
			if start == 0 {
				return makeRangeResp(r, payload, start, end, 8192, 0, -1), nil
			}
			// Trickle faster than stallTimeout (250ms) but slower than partTimeout (80ms).
			return makeRangeResp(r, payload, start, end, 16, 25*time.Millisecond, -1), nil
		}
		var d time.Duration
		if start == 0 {
			d = 30 * time.Millisecond
		}
		return makeRangeResp(r, payload, start, end, 8192, d, -1), nil
	}))

	dest := filepath.Join(t.TempDir(), "kernel.zip")
	opts := defaultKernelDownloadOptions()
	opts.probeBytes = 16 << 10
	opts.chunkSize = 48 << 10
	opts.concurrency = 1
	opts.stallTimeout = 250 * time.Millisecond
	opts.partTimeout = 80 * time.Millisecond
	opts.retryDelay = 0
	opts.client = client
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://tarpit.test/kernel.zip", "https://fast.test/kernel.zip"}, dest, opts); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, payload) {
		t.Fatal("bytes mismatch")
	}
}

func TestDownloadKernelCompletesTinyAndUnknownLengthStreams(t *testing.T) {
	for _, unknownLen := range []bool{false, true} {
		name := "known-length"
		if unknownLen {
			name = "unknown-length"
		}
		t.Run(name, func(t *testing.T) {
			payload := []byte("tiny-fingerprint-payload")
			client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return makeFullResp(r, payload, 64, 0, -1, unknownLen), nil
			}))
			dest := filepath.Join(t.TempDir(), "tiny.zip")
			var last [2]int64
			opts := defaultKernelDownloadOptions()
			opts.probeBytes = 64 << 10
			opts.client = client
			opts.onProgress = func(done, total int64) { last = [2]int64{done, total} }
			if err := downloadArchiveWithOptions(t.Context(), []string{"https://single.test/tiny.zip"}, dest, opts); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(dest)
			if !bytes.Equal(got, payload) {
				t.Fatalf("got %q, want %q", got, payload)
			}
			if last != [2]int64{int64(len(payload)), int64(len(payload))} {
				t.Fatalf("last progress = %v, want %d/%d", last, len(payload), len(payload))
			}
		})
	}
}

func TestDownloadKernelRejectsInvalidRangesSizesAndPreservesExistingDest(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		rt   roundTripFunc
		want string
	}{
		{
			name: "bad-start",
			rt: func(r *http.Request) (*http.Response, error) {
				return makeStatusResp(r, http.StatusPartialContent, "abcd", map[string]string{"Content-Range": "bytes 1-4/8"}), nil
			},
			want: "范围不匹配",
		},
		{
			name: "short-body",
			rt: func(r *http.Request) (*http.Response, error) {
				return makeStatusResp(r, http.StatusPartialContent, "ab", map[string]string{"Content-Range": "bytes 0-3/8"}), nil
			},
			want: "下载不完整",
		},
		{
			name: "total-too-large",
			rt: func(r *http.Request) (*http.Response, error) {
				return makeStatusResp(r, http.StatusPartialContent, "abcd", map[string]string{"Content-Range": "bytes 0-3/1073741825"}), nil
			},
			want: "范围不匹配",
		},
		{
			name: "full-too-large",
			rt: func(r *http.Request) (*http.Response, error) {
				resp := makeStatusResp(r, http.StatusOK, "abcd", nil)
				resp.ContentLength = maxArchiveSize + 1
				return resp, nil
			},
			want: "大小异常",
		},
		{
			name: "changed-total-on-chunk",
			rt: func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Range") == "bytes=0-3" {
					return makeStatusResp(r, http.StatusPartialContent, "abcd", map[string]string{"Content-Range": "bytes 0-3/8"}), nil
				}
				return makeStatusResp(r, http.StatusPartialContent, "efgh", map[string]string{"Content-Range": "bytes 4-7/10"}), nil
			},
			want: "范围不匹配",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dest := filepath.Join(dir, tc.name+".bin")
			opts := defaultKernelDownloadOptions()
			opts.probeBytes = 4
			opts.chunkSize = 4
			opts.concurrency = 1
			opts.retryDelay = 0
			opts.client = testDownloadClient(tc.rt)
			err := downloadArchiveWithOptions(t.Context(), []string{"https://example.test/archive"}, dest, opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
			if _, statErr := os.Stat(dest); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("partial file was not removed: %v", statErr)
			}
		})
	}

	existing := filepath.Join(dir, "existing.bin")
	if err := os.WriteFile(existing, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := defaultKernelDownloadOptions()
	if err := downloadArchiveWithOptions(t.Context(), []string{"https://example.test/archive"}, existing, opts); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected os.ErrExist, got %v", err)
	}
	if data, _ := os.ReadFile(existing); string(data) != "keep-me" {
		t.Fatalf("existing file altered: %q", data)
	}
}

func TestDownloadKernelFormatsTimeoutErrorCleanly(t *testing.T) {
	client := testDownloadClient(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: "https://github.com/repo/kernel.zip", Err: context.DeadlineExceeded}
	}))
	dest := filepath.Join(t.TempDir(), "kernel.zip")
	opts := defaultKernelDownloadOptions()
	opts.client = client
	err := downloadArchiveWithOptions(t.Context(), []string{"https://github.com/repo/kernel.zip"}, dest, opts)
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, downloadErrorPrefix+":") || !strings.Contains(msg, "github.com: 连接超时 (github.com)") {
		t.Fatalf("unexpected error format: %q", msg)
	}
}

func TestNewKernelDownloadClientProxy(t *testing.T) {
	for _, proxy := range []string{"http://127.0.0.1:7890", "socks5://127.0.0.1:1080"} {
		client, cleanup, err := newKernelDownloadClient(proxy)
		if err != nil {
			t.Fatalf("proxy %q failed: %v", proxy, err)
		}
		tr := client.Transport.(*http.Transport)
		req, _ := http.NewRequest(http.MethodGet, "https://github.com/test", nil)
		got, err := tr.Proxy(req)
		cleanup()
		if err != nil || got == nil || got.String() != proxy {
			t.Fatalf("proxy %q resolved to %v (%v)", proxy, got, err)
		}
	}
	if _, _, err := newKernelDownloadClient("://bad-proxy"); err == nil {
		t.Fatal("expected error for malformed proxy URL")
	}
}

func TestObtainArchiveChecksumMismatchFallsBackToDirectAndNetworkFailureDoesNotRepeatDirect(t *testing.T) {
	good := []byte("verified-kernel-archive")
	sum := sha256.Sum256(good)
	release := Release{
		Version: Version(),
		build:   kernelBuild{File: "fixture.zip", SHA256: hex.EncodeToString(sum[:]), RelExe: testExecutable(t)},
	}
	prev := kernelDownloadFn
	t.Cleanup(func() { kernelDownloadFn = prev })

	// Case 1: Mirror returns corrupt archive -> falls back to direct-only (mirrors=nil, directFirst=true).
	var calls int
	var gotDirectOnly bool
	kernelDownloadFn = func(_ context.Context, _, dest, _ string, mirrors []string, directFirst bool, _ func(int64, int64)) error {
		calls++
		if calls == 1 {
			if len(mirrors) == 0 {
				t.Fatal("first attempt should include default mirrors")
			}
			return os.WriteFile(dest, []byte("corrupt"), 0o600)
		}
		gotDirectOnly = len(mirrors) == 0 && directFirst
		return os.WriteFile(dest, good, 0o600)
	}
	dest := filepath.Join(t.TempDir(), "ok.zip")
	if err := obtainArchive(t.Context(), dest, "", "", release, nil); err != nil {
		t.Fatalf("expected direct fallback to succeed: %v", err)
	}
	if calls != 2 || !gotDirectOnly {
		t.Fatalf("calls=%d gotDirectOnly=%v, want 2 and true", calls, gotDirectOnly)
	}

	// Case 2: Pure network failure across all routes -> does NOT repeat a redundant direct-only attempt.
	calls = 0
	netErr := errors.New("Chromium 内核下载失败: gh-proxy.org: 连接超时, github.com: 连接超时")
	kernelDownloadFn = func(_ context.Context, _, _, _ string, _ []string, _ bool, _ func(int64, int64)) error {
		calls++
		return netErr
	}
	dest2 := filepath.Join(t.TempDir(), "fail.zip")
	err := obtainArchive(t.Context(), dest2, "", "", release, nil)
	if calls != 1 || err == nil || !strings.Contains(err.Error(), "gh-proxy.org") {
		t.Fatalf("calls=%d err=%v, want single attempt preserving multi-route error", calls, err)
	}
}
