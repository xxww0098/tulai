package tasks

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/cdp"
	"github.com/xxww0098/tulai/internal/dedup"
	"github.com/xxww0098/tulai/internal/download"
	"github.com/xxww0098/tulai/internal/images"
	"github.com/xxww0098/tulai/internal/logging"
	"github.com/xxww0098/tulai/internal/strategy"
)

// 限制解码分配，仍允许 8K 结果图。
const maxResultPixels = 32 * 1024 * 1024

func decodeValidRawResult(data []byte) (image.Image, string, bool) {
	if !images.AcceptGenerated(data) {
		return nil, "", false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Height <= 0 || int64(cfg.Width) > maxResultPixels/int64(cfg.Height) {
		return nil, "", false
	}
	decoded, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", false
	}
	return decoded, format, true
}

func validRawResult(data []byte) bool {
	_, _, ok := decodeValidRawResult(data)
	return ok
}

// prefetchResults 在同一页里并行下载多张结果。单张仍走原来的逐张抓取。
func prefetchResults(strat strategy.Strategy, sess *cdp.Session, results []strategy.Result) [][]byte {
	out := make([][]byte, len(results))
	fetch, ok := strat.(interface {
		FetchResultList(*cdp.Session, []string) [][]byte
	})
	if !ok || sess == nil {
		return out
	}
	var urls []string
	var idx []int
	for i, r := range results {
		if r.Data == nil && r.URL != "" {
			url := r.URL
			if r.RawURL != "" {
				url = r.RawURL
			}
			urls = append(urls, url)
			idx = append(idx, i)
		}
	}
	if len(urls) < 2 {
		return out
	}
	got := fetch.FetchResultList(sess, urls)
	for n, data := range got {
		if n < len(idx) {
			out[idx[n]] = data
		}
	}
	return out
}

// newResultFetcher 按这次运行的设置建结果图下载器。
// 站点并发和限速在整批任务之间共用，不是每张图各算一份。
// 三项设置都没配时不启用兜底，测试和直接调用引擎的地方不会意外发起网络请求。
func newResultFetcher(opts Options) *download.Fetcher {
	if opts.DownloadConcurrency <= 0 && opts.DownloadRetries <= 0 && opts.DownloadRateKBps <= 0 {
		return nil
	}
	conc := opts.DownloadConcurrency
	if conc <= 0 {
		conc = 2
	}
	var band *download.BandwidthLimiter
	if opts.DownloadRateKBps > 0 {
		band = download.NewBandwidthLimiter(int64(opts.DownloadRateKBps) * 1024)
	}
	return &download.Fetcher{
		Getter:    download.NewHTTPGetter(browser.CurrentProxyServer()),
		Host:      download.NewHostLimiter(conc),
		Bandwidth: band,
		Retries:   opts.DownloadRetries,
	}
}

// fetchViaDownload 是不经过页面、直接按地址取结果的兜底路径。
func (e *Engine) fetchViaDownload(ctx context.Context, rawURL string) ([]byte, error) {
	e.mu.Lock()
	fetcher := e.dlFetch
	if fetcher == nil {
		fetcher = newResultFetcher(e.opts)
		e.dlFetch = fetcher
	}
	e.mu.Unlock()
	if fetcher == nil {
		return nil, errors.New("下载设置没有启用")
	}
	return fetcher.FetchBytes(ctx, rawURL, nil)
}

type preparedResult struct {
	index    int
	result   strategy.Result
	data     []byte
	decoded  image.Image
	format   string
	cfg      image.Config
	hash     string
	usingRaw bool
}

func (e *Engine) selectAndReserveFissionCandidate(sigs []fissionCandidate, motherSig *dedup.Signature) (int, uint64, bool) {
	e.fissionMu.Lock()
	defer e.fissionMu.Unlock()
	chosen := pickBestFissionCandidate(sigs, e.fissionHashes, motherSig)
	if chosen < 0 {
		chosen = 0
	}
	for _, s := range sigs {
		if s.index == chosen {
			if !s.sig.Flat {
				e.fissionHashes = append(e.fissionHashes, s.sig.Hash)
				return chosen, s.sig.Hash, true
			}
			break
		}
	}
	return chosen, 0, false
}

func (e *Engine) reserveFissionHash(decoded image.Image) (uint64, bool) {
	if decoded == nil {
		return 0, false
	}
	sig := dedup.PerceptualHashImage(decoded)
	if sig.Flat {
		return 0, false
	}
	e.fissionMu.Lock()
	e.fissionHashes = append(e.fissionHashes, sig.Hash)
	e.fissionMu.Unlock()
	return sig.Hash, true
}

func (e *Engine) releaseFissionHash(hash uint64) {
	e.fissionMu.Lock()
	defer e.fissionMu.Unlock()
	for i := len(e.fissionHashes) - 1; i >= 0; i-- {
		if e.fissionHashes[i] == hash {
			e.fissionHashes = append(e.fissionHashes[:i], e.fissionHashes[i+1:]...)
			return
		}
	}
}

func (e *Engine) prepareResultCandidate(ctx context.Context, i int, r strategy.Result, batched [][]byte, t *Task, strat strategy.Strategy, sess *cdp.Session) (*preparedResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data := r.Data
	decoded := r.Decoded
	format := r.Format
	var err error
	usingRaw := false
	if data == nil && i < len(batched) && batched[i] != nil {
		data = batched[i]
		if r.RawURL != "" {
			if img, fmtName, ok := decodeValidRawResult(data); ok {
				usingRaw, decoded, format = true, img, fmtName
			} else {
				data = nil
			}
		}
	}
	if data == nil && r.RawURL != "" {
		if fetch, ok := strat.(interface {
			FetchRawResultBytes(*cdp.Session, string) ([]byte, error)
		}); ok {
			data, err = fetch.FetchRawResultBytes(sess, r.RawURL)
		} else {
			data, err = strat.FetchResultBytes(sess, r.RawURL)
		}
		if err == nil {
			if img, fmtName, ok := decodeValidRawResult(data); ok {
				usingRaw, decoded, format = true, img, fmtName
			} else {
				data = nil
			}
		}
	}
	if data == nil {
		data, err = strat.FetchResultBytes(sess, r.URL)
	}
	if data == nil && ctx.Err() == nil {
		// 页面内 fetch 拿不到时，用下载引擎按地址再取一次：带重试、站点并发和限速。
		if via, dlErr := e.fetchViaDownload(ctx, r.URL); dlErr == nil {
			data, err = via, nil
			logging.Log.Debugf("候选图 #%d 页面取回失败，改用下载引擎", i+1)
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		logging.Log.Warning("候选图 #%d 抓取失败: %s", i+1, strings.SplitN(err.Error(), "?", 2)[0])
		if parsed, parseErr := url.Parse(r.URL); parseErr == nil {
			path := []rune(parsed.EscapedPath())
			if len(path) > 220 {
				path = path[:220]
			}
			logging.Log.Debugf("候选图 #%d URL: scheme=%s; host=%s; path=%s", i+1, parsed.Scheme, parsed.Host, string(path))
		}
		return nil, nil
	}
	if !images.IsValidImageBytes(data) {
		if r.Data != nil {
			return nil, fmt.Errorf("网页下载结果 #%d 校验失败: 文件为空或图片格式不支持", i+1)
		}
		logging.Log.Debugf("候选图 #%d 不是有效图片", i+1)
		return nil, nil
	}
	var cfg image.Config
	if decoded != nil && format != "" {
		b := decoded.Bounds()
		cfg = image.Config{Width: b.Dx(), Height: b.Dy()}
	} else {
		cfg, format, err = image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			if r.Data != nil {
				return nil, fmt.Errorf("网页下载结果 #%d 校验失败: 无法解析图片格式: %w", i+1, err)
			}
			logging.Log.Debugf("候选图 #%d 无法解析图片格式", i+1)
			return nil, nil
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width) > maxResultPixels/int64(cfg.Height) {
			if r.Data != nil {
				return nil, fmt.Errorf("网页下载结果 #%d 校验失败: 图片尺寸超出上限: %dx%d", i+1, cfg.Width, cfg.Height)
			}
			logging.Log.Debugf("候选图 #%d 图片尺寸超出上限: %dx%d", i+1, cfg.Width, cfg.Height)
			return nil, nil
		}
		decoded, _, err = image.Decode(bytes.NewReader(data))
		if err != nil {
			if r.Data != nil {
				return nil, fmt.Errorf("网页下载结果 #%d 校验失败: 无法完整解码: %w", i+1, err)
			}
			logging.Log.Debugf("候选图 #%d 无法完整解码", i+1)
			return nil, nil
		}
	}
	if len(data) < images.MinGeneratedBytes || cfg.Width < images.MinGeneratedSide || cfg.Height < images.MinGeneratedSide {
		logging.Log.Debugf("候选图 #%d 不是生成图（%d 字节，%dx%d），已忽略", i+1, len(data), cfg.Width, cfg.Height)
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	hash := images.SHA256(data)
	if t.savedHashes[hash] {
		t.matchedSavedResult = true
		return nil, nil
	}
	for _, source := range t.Images {
		if h := e.sourceHash(source); h != "" && h == hash {
			logging.Log.Debugf("候选图 #%d 与本任务的源图相同", i+1)
			return nil, nil
		}
	}
	return &preparedResult{
		index:    i,
		result:   r,
		data:     data,
		decoded:  decoded,
		format:   format,
		cfg:      cfg,
		hash:     hash,
		usingRaw: usingRaw,
	}, nil
}

// prepareInMemoryCandidates 并行解码已在内存中的多张候选结果（不触碰 CDP 会话或任务可变字段），
// 用于加速豆包 4 图自由生图与裂变多候选的解码/校验阶段。
func (e *Engine) prepareInMemoryCandidates(ctx context.Context, results []strategy.Result, batched [][]byte) ([]*preparedResult, []error, []bool) {
	n := len(results)
	cands := make([]*preparedResult, n)
	errs := make([]error, n)
	handled := make([]bool, n)
	var workIdx []int
	for i, r := range results {
		if r.Data != nil || (i < len(batched) && batched[i] != nil) {
			workIdx = append(workIdx, i)
		}
	}
	if len(workIdx) < 2 {
		return cands, errs, handled
	}
	jobs := make(chan int, len(workIdx))
	for _, i := range workIdx {
		jobs <- i
	}
	close(jobs)
	workers := min(4, max(1, runtime.NumCPU()), len(workIdx))
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range jobs {
				if err := ctx.Err(); err != nil {
					errs[i] = err
					handled[i] = true
					continue
				}
				r := results[i]
				data := r.Data
				decoded := r.Decoded
				format := r.Format
				usingRaw := false
				if data == nil && i < len(batched) && batched[i] != nil {
					data = batched[i]
					if r.RawURL != "" {
						if img, fmtName, ok := decodeValidRawResult(data); ok {
							usingRaw, decoded, format = true, img, fmtName
						} else {
							// RawURL 解码无效时交回主循环走 FetchResultBytes 兜底
							continue
						}
					}
				}
				if data == nil {
					continue
				}
				handled[i] = true
				if !images.IsValidImageBytes(data) {
					if r.Data != nil {
						errs[i] = fmt.Errorf("网页下载结果 #%d 校验失败: 文件为空或图片格式不支持", i+1)
					} else {
						logging.Log.Debugf("候选图 #%d 不是有效图片", i+1)
					}
					continue
				}
				var cfg image.Config
				var err error
				if decoded != nil && format != "" {
					b := decoded.Bounds()
					cfg = image.Config{Width: b.Dx(), Height: b.Dy()}
				} else {
					cfg, format, err = image.DecodeConfig(bytes.NewReader(data))
					if err != nil {
						if r.Data != nil {
							errs[i] = fmt.Errorf("网页下载结果 #%d 校验失败: 无法解析图片格式: %w", i+1, err)
						} else {
							logging.Log.Debugf("候选图 #%d 无法解析图片格式", i+1)
						}
						continue
					}
					if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width) > maxResultPixels/int64(cfg.Height) {
						if r.Data != nil {
							errs[i] = fmt.Errorf("网页下载结果 #%d 校验失败: 图片尺寸超出上限: %dx%d", i+1, cfg.Width, cfg.Height)
						} else {
							logging.Log.Debugf("候选图 #%d 图片尺寸超出上限: %dx%d", i+1, cfg.Width, cfg.Height)
						}
						continue
					}
					decoded, _, err = image.Decode(bytes.NewReader(data))
					if err != nil {
						if r.Data != nil {
							errs[i] = fmt.Errorf("网页下载结果 #%d 校验失败: 无法完整解码: %w", i+1, err)
						} else {
							logging.Log.Debugf("候选图 #%d 无法完整解码", i+1)
						}
						continue
					}
				}
				if len(data) < images.MinGeneratedBytes || cfg.Width < images.MinGeneratedSide || cfg.Height < images.MinGeneratedSide {
					logging.Log.Debugf("候选图 #%d 不是生成图（%d 字节，%dx%d），已忽略", i+1, len(data), cfg.Width, cfg.Height)
					continue
				}
				if err := ctx.Err(); err != nil {
					errs[i] = err
					continue
				}
				cands[i] = &preparedResult{
					index:    i,
					result:   r,
					data:     data,
					decoded:  decoded,
					format:   format,
					cfg:      cfg,
					hash:     images.SHA256(data),
					usingRaw: usingRaw,
				}
			}
		})
	}
	wg.Wait()
	return cands, errs, handled
}

func (e *Engine) filterPreparedCandidate(i int, cand *preparedResult, t *Task) *preparedResult {
	if cand == nil {
		return nil
	}
	if t.savedHashes[cand.hash] {
		t.matchedSavedResult = true
		return nil
	}
	for _, source := range t.Images {
		if h := e.sourceHash(source); h != "" && h == cand.hash {
			logging.Log.Debugf("候选图 #%d 与本任务的源图相同", i+1)
			return nil
		}
	}
	return cand
}

// saveResults 校验 + 去重 + 按日期目录落盘。
func (e *Engine) saveResults(ctx context.Context, t *Task, strat strategy.Strategy, sess *cdp.Session, results []strategy.Result) ([]string, error) {
	t.matchedSavedResult = false
	if e.opts.Fission && len(t.Results) > 0 {
		t.matchedSavedResult = true
		return nil, nil
	}
	var saved []string
	batched := prefetchResults(strat, sess, results)
	preCands, preErrs, preHandled := e.prepareInMemoryCandidates(ctx, results, batched)
	nextCandidate := func(i int, r strategy.Result) (*preparedResult, error) {
		if preHandled[i] {
			if preErrs[i] != nil {
				return nil, preErrs[i]
			}
			return e.filterPreparedCandidate(i, preCands[i], t), nil
		}
		return e.prepareResultCandidate(ctx, i, r, batched, t, strat, sess)
	}
	if e.opts.Fission && len(results) > 1 {
		// 裂变场景且平台单次返回多张候选时（如千问每次返回 2 张），
		// 先收集全部有效候选并按 pHash 与已保存结果/母图的最大结构差异择优保留 1 张。
		var pool []*preparedResult
		var sigs []fissionCandidate
		for i, r := range results {
			cand, err := nextCandidate(i, r)
			if err != nil {
				return saved, err
			}
			if cand == nil {
				continue
			}
			sigs = append(sigs, fissionCandidate{
				index: len(pool),
				sig:   dedup.PerceptualHashImage(cand.decoded),
			})
			pool = append(pool, cand)
		}
		if len(pool) > 0 {
			var motherSig *dedup.Signature
			if len(t.Images) == 1 {
				motherSig = e.sourceSignature(t.Images[0])
			}
			chosen, reservedHash, hasReserved := e.selectAndReserveFissionCandidate(sigs, motherSig)
			if chosen < 0 || chosen >= len(pool) {
				chosen = 0
			}
			if len(pool) > 1 {
				logging.Log.Debugf("#%d 裂变多候选择优：共 %d 张有效候选，选用 #%d", t.Index, len(pool), pool[chosen].index+1)
			}
			path, err := e.writePreparedResult(ctx, t, pool[chosen], hasReserved)
			if path != "" {
				saved = append(saved, path)
			} else if hasReserved {
				e.releaseFissionHash(reservedHash)
			}
			if err != nil {
				return saved, err
			}
		}
	} else {
		for i, r := range results {
			if e.opts.Fission && len(saved) > 0 {
				break
			}
			cand, err := nextCandidate(i, r)
			if err != nil {
				return saved, err
			}
			if cand == nil {
				continue
			}
			var reservedHash uint64
			hasReserved := false
			if e.opts.Fission {
				reservedHash, hasReserved = e.reserveFissionHash(cand.decoded)
			}
			path, err := e.writePreparedResult(ctx, t, cand, hasReserved)
			if path != "" {
				saved = append(saved, path)
			} else if hasReserved {
				e.releaseFissionHash(reservedHash)
			}
			if err != nil {
				return saved, err
			}
		}
	}
	if len(saved) > 0 {
		e.traceTask(t, "save", fmt.Sprintf("#%d 保存 %d 张", t.Index, len(saved)), len(saved), 0, nil)
	}
	return saved, nil
}

func (e *Engine) writePreparedResult(ctx context.Context, t *Task, cand *preparedResult, fissionHashReserved bool) (string, error) {
	i := cand.index
	r := cand.result
	data := cand.data
	decoded := cand.decoded
	format := cand.format
	cfg := cand.cfg
	hash := cand.hash
	usingRaw := cand.usingRaw
	if e.opts.Wash && cfg.Width >= 256 && cfg.Height >= 256 {
		var srcSig *dedup.Signature
		if len(t.Images) == 1 {
			srcSig = e.sourceSignature(t.Images[0])
		}
		if rep := inspectWashQuality(decoded, srcSig); !rep.OK() {
			note := rep.Summary()
			if t.QualityNote == "" {
				t.QualityNote = note
			} else if !strings.Contains(t.QualityNote, note) {
				t.QualityNote += "；" + note
			}
			logging.Log.Warning("#%d 图片 #%d 洗图质检提醒：%s（已正常保存）", t.Index, i+1, note)
		}
	}
	// 单次解码/单次编码管线：去水印与洗图转 PNG 在已解码像素上串行完成，保持网页原图尺寸不二次变更。
	needsEncode := false
	if ((t.Platform == "豆包" && !usingRaw) || t.Platform == "即梦") && !r.WatermarkRemoved && watermarkStaticImage(data, format) {
		repaired, changed, repairErr := images.RemoveWatermark(ctx, decoded, t.Platform)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if repairErr == nil && changed {
			decoded, format, needsEncode = repaired, "png", true
			if t.Platform == "即梦" {
				logging.Log.Info("#%d 图片 #%d 已去除即梦水印", t.Index, i+1)
			}
		} else if repairErr != nil {
			logging.Log.Warning("#%d 图片 #%d 去水印失败，保留原图: %s", t.Index, i+1, repairErr)
		} else if t.Platform == "即梦" {
			logging.Log.Debugf("#%d 图片 #%d 未检测到即梦水印，保留原图", t.Index, i+1)
		} else {
			logging.Log.Warning("#%d 图片 #%d 未匹配到已支持的水印，保留原图", t.Index, i+1)
		}
	}
	targetFormat := format
	ext := "." + format
	if format == "jpeg" {
		ext = ".jpg"
	}
	// 洗图结果统一存 PNG，白底主体图后面还要再加工。
	if e.opts.Wash && targetFormat != "png" {
		targetFormat, ext, needsEncode = "png", ".png", true
	}
	if needsEncode {
		encoded, encErr := images.EncodePNG(decoded)
		if encErr != nil {
			return "", fmt.Errorf("结果 #%d 编码 PNG 失败: %w", i+1, encErr)
		}
		data = encoded
	}
	dir := e.opts.ResultDir(time.Now())
	stem, style := e.opts.resultName(t.Prompt, resultSource(t))
	path, err := writeNumberedFile(ctx, dir, stem, style, ext, data)
	if err != nil {
		return "", err
	}
	if e.opts.Fission && !fissionHashReserved {
		e.reserveFissionHash(decoded)
	}
	if t.savedHashes == nil {
		t.savedHashes = make(map[string]bool)
	}
	t.savedHashes[hash] = true
	// 扩展下载已经换成去水印 PNG 时，不再按实验开关另存一份。
	if (t.Platform != "千问" && t.Platform != "千问国际") || !e.opts.RemoveWatermark || r.WatermarkRemoved {
		return path, nil
	}
	if !watermarkStaticImage(data, format) {
		logging.Log.Warning("#%d 图片 #%d 跳过去水印：仅支持静态 PNG/JPEG/WebP，原图已保留", t.Index, i+1)
		return path, nil
	}
	logging.Log.Info("#%d 图片 #%d 正在计算去水印，原图已保留", t.Index, i+1)
	repaired, changed, repairErr := images.RemoveWatermark(ctx, decoded, t.Platform)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return path, ctxErr
	}
	if repairErr != nil {
		logging.Log.Warning("#%d 图片 #%d 去水印失败，保留原图: %s", t.Index, i+1, repairErr)
		return path, nil
	}
	if !changed {
		logging.Log.Warning("#%d 图片 #%d 未匹配到已支持的水印，保留原图", t.Index, i+1)
		return path, nil
	}
	repairData, repairErr := images.EncodePNG(repaired)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return path, ctxErr
	}
	if repairErr == nil {
		repairBase := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + "_去水印"
		var repairPath string
		repairPath, repairErr = writeResultFile(ctx, dir, repairBase, ".png", repairData)
		if errors.Is(repairErr, os.ErrExist) {
			repairPath, repairErr = writeNumberedFile(ctx, dir, repairBase, defaultNumberFmt, ".png", repairData)
		}
		if repairErr == nil {
			path = repairPath
			logging.Log.Success("#%d 图片 #%d 已另存去水印版本，原图已保留", t.Index, i+1)
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return path, ctxErr
	}
	if repairErr != nil {
		logging.Log.Warning("#%d 图片 #%d 去水印版本保存失败，保留原图: %s", t.Index, i+1, repairErr)
	}
	return path, nil
}

// numberFmt 是文件名里序号的拼法。默认「词根_01」，自动编号时前缀直接拼补零序号（前缀001）。
type numberFmt struct {
	sep   string // 词根和序号之间的分隔符
	width int    // 补零位数，0 不补零
	start int    // 起始序号，目录里已有更大的号时让位
}

var defaultNumberFmt = numberFmt{sep: "_", width: 2, start: 1}

// fileSlot 串行分配同一个目录、同一个词根的序号。
// 两个任务同时保存同一个名字时，必须先占住下一个号再写，避免写到同一个文件。
type fileSlot struct {
	mu    sync.Mutex
	next  int
	start int // 上次校准用的起始值；起始值变了就重新对表，保证每次运行都生效
}

var fileSlots sync.Map

func slotFor(dir, stem, sep string) *fileSlot {
	key := dir + "\x00" + stem + "\x00" + sep
	if v, ok := fileSlots.Load(key); ok {
		return v.(*fileSlot)
	}
	v, _ := fileSlots.LoadOrStore(key, &fileSlot{})
	return v.(*fileSlot)
}

// writeNumberedFile 按词根和序号格式写成「词根_01」或「前缀001」……同一天已有的号继续往后排，不覆盖。
func writeNumberedFile(ctx context.Context, dir, stem string, style numberFmt, ext string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(stem) == "" && style.sep != "" {
		stem = "文生图"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建结果目录失败: %w", err)
	}
	slot := slotFor(dir, stem, style.sep)
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if slot.next < 1 || slot.start != style.start {
		slot.next = highestNumber(dir, stem, style.sep) + 1
		if style.start > slot.next {
			slot.next = style.start
		}
		slot.start = style.start
	}
	for slot.next <= 100000 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		path := filepath.Join(dir, stem+style.sep+padNumber(slot.next, style.width)+ext)
		err := createExclusive(ctx, path, data)
		if errors.Is(err, os.ErrExist) {
			slot.next++
			continue
		}
		if err != nil {
			return "", err
		}
		slot.next++
		return path, nil
	}
	return "", errors.New("结果序号已用尽")
}

// padNumber 按位数补零。位数是 0 或数字已经不小于位数时原样返回。
func padNumber(n, width int) string {
	value := strconv.Itoa(n)
	if width > len(value) {
		return strings.Repeat("0", width-len(value)) + value
	}
	return value
}

// highestNumber 是目录里按「词根+序号」拼法的最大序号。去水印副本带别的后缀，不占这个号。
func highestNumber(dir, stem, sep string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	prefix := stem + sep
	max := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		if !strings.HasPrefix(base, prefix) {
			continue
		}
		num := base[len(prefix):]
		if num == "" || strings.TrimLeft(num, "0123456789") != "" {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil || n <= 0 {
			continue
		}
		if n > max {
			max = n
		}
	}
	return max
}

// writeResultFile 按给定文件名独占创建。重名返回 os.ErrExist，不覆盖。
func writeResultFile(ctx context.Context, dir, base, ext string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建结果目录失败: %w", err)
	}
	path := filepath.Join(dir, base+ext)
	if err := createExclusive(ctx, path, data); err != nil {
		return "", err
	}
	return path, nil
}

// createExclusive 独占创建。取消或写入失败只清理本次未完成文件。
func createExclusive(ctx context.Context, path string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err == nil {
		_, err = file.Write(data)
	}
	err = errors.Join(err, file.Close())
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func watermarkStaticImage(data []byte, format string) bool {
	switch format {
	case "jpeg":
		return true
	case "png":
		for offset := 8; offset <= len(data)-12; {
			size := uint64(binary.BigEndian.Uint32(data[offset:]))
			if string(data[offset+4:offset+8]) == "acTL" {
				return false
			}
			if size+12 > uint64(len(data)-offset) {
				return false
			}
			offset += int(size) + 12
		}
		return true
	case "webp":
		for offset := 12; offset <= len(data)-8; {
			size := uint64(binary.LittleEndian.Uint32(data[offset+4:]))
			kind := string(data[offset : offset+4])
			if size+8 > uint64(len(data)-offset) {
				return false
			}
			if kind == "ANIM" || kind == "ANMF" || (kind == "VP8X" && size > 0 && data[offset+8]&2 != 0) {
				return false
			}
			offset += int(size) + 8 + int(size&1)
		}
		return true
	}
	return false
}
