package ui

import (
	"bytes"
	"container/list"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/xxww0098/tulai/internal/imageedit"
)

// MediaScheme is the custom URL scheme registered with MyGo Protocol.Handle.
const MediaScheme = "tulaimedia"

const (
	mediaMaxTokens      = 16384
	mediaThumbCacheMax  = 64 << 20  // 64 MiB bounded in-memory thumbnail cache
	mediaThumbDiskMax   = 256 << 20 // 256 MiB bounded disk thumbnail cache
	mediaThumbMaxWidth  = 2048
	mediaThumbPNGCutoff = 300 << 10 // keep transparent PNG thumbs <= 300 KiB; fallback to JPEG otherwise
	mediaStatCacheTTL   = time.Second
)

// MediaOrigin returns the platform-aware base origin for the tulaimedia scheme.
// Windows WebView2 only intercepts http://<scheme>.localhost, while macOS WKWebView
// and Linux WebKitGTK intercept <scheme>://localhost natively.
func MediaOrigin() string {
	return mediaOriginForGOOS(runtime.GOOS)
}

func mediaOriginForGOOS(goos string) string {
	if goos == "windows" {
		return "http://" + MediaScheme + ".localhost"
	}
	return MediaScheme + "://localhost"
}

type thumbCacheKey struct {
	path  string
	mtime int64
	width int
}

type thumbCacheEntry struct {
	key         thumbCacheKey
	contentType string
	data        []byte
}

type thumbInflightCall struct {
	done        chan struct{}
	contentType string
	data        []byte
	rawFallback []byte
	err         error
	notFound    bool
}

type statCacheEntry struct {
	mtime int64
	at    time.Time
}

// MediaHandler serves opaque-token local images (with optional on-the-fly thumbnail
// resizing) and zero-reencode live buffers (CDP drawer frames, image editor previews)
// over MyGo's custom protocol handler.
type MediaHandler struct {
	app          *App
	origin       string
	diskThumbDir string

	tokenMu     sync.RWMutex
	pathToToken map[string]string
	tokenToPath map[string]string
	tokenOrder  []string

	statMu    sync.RWMutex
	statCache map[string]statCacheEntry

	thumbMu       sync.Mutex
	thumbLRU      *list.List
	thumbIndex    map[thumbCacheKey]*list.Element
	thumbInflight map[thumbCacheKey]*thumbInflightCall
	thumbBytes    int64
	decodeSem     chan struct{}
}

// NewMediaHandler constructs a MediaHandler bound to app.
func NewMediaHandler(app *App) *MediaHandler {
	workers := runtime.GOMAXPROCS(0)
	if workers < 2 {
		workers = 2
	}
	if workers > 8 {
		workers = 8
	}
	diskDir := ""
	if app != nil && app.dataRoot != "" {
		diskDir = filepath.Join(app.dataRoot, "cache", "thumbs")
	}
	return &MediaHandler{
		app:           app,
		origin:        MediaOrigin(),
		diskThumbDir:  diskDir,
		pathToToken:   make(map[string]string),
		tokenToPath:   make(map[string]string),
		statCache:     make(map[string]statCacheEntry),
		thumbLRU:      list.New(),
		thumbIndex:    make(map[thumbCacheKey]*list.Element),
		thumbInflight: make(map[thumbCacheKey]*thumbInflightCall),
		decodeSem:     make(chan struct{}, workers),
	}
}

// Origin returns the scheme origin used to build URLs.
func (m *MediaHandler) Origin() string {
	if m == nil || m.origin == "" {
		return MediaOrigin()
	}
	return m.origin
}

// FileURL registers p in the opaque token table and returns a cache-busted media URL:
//
//	<origin>/file?t=<opaqueToken>&v=<mtimeUnixNano>
//
// The frontend may freely append `&w=<px>` for resized thumbnails (< 150 KiB) or omit
// `w` / pass `w=0` for the full-resolution original file.
func (m *MediaHandler) FileURL(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") || strings.HasPrefix(p, "data:") || strings.HasPrefix(p, MediaScheme+"://") {
		return p
	}
	if !filepath.IsAbs(p) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
	}
	p = filepath.Clean(p)
	tok := m.registerToken(p)
	var mtime int64
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		mtime = st.ModTime().UnixNano()
	}
	if mtime > 0 {
		return m.Origin() + "/file?t=" + tok + "&v=" + strconv.FormatInt(mtime, 10)
	}
	return m.Origin() + "/file?t=" + tok
}

// FileURLCached returns the same cache-busted media URL as FileURL but caches os.Stat
// mtime lookups for 1 second to avoid stat storms during high-frequency DTO builds.
// Call InvalidatePath when tulai overwrites a file in place.
func (m *MediaHandler) FileURLCached(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") || strings.HasPrefix(p, "data:") || strings.HasPrefix(p, MediaScheme+"://") {
		return p
	}
	if !filepath.IsAbs(p) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
	}
	p = filepath.Clean(p)
	tok := m.registerToken(p)
	now := time.Now()
	m.statMu.RLock()
	ce, ok := m.statCache[p]
	m.statMu.RUnlock()
	var mtime int64
	if ok && now.Sub(ce.at) < mediaStatCacheTTL {
		mtime = ce.mtime
	} else {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			mtime = st.ModTime().UnixNano()
		}
		m.statMu.Lock()
		if len(m.statCache) >= mediaMaxTokens {
			clear(m.statCache)
		}
		m.statCache[p] = statCacheEntry{mtime: mtime, at: now}
		m.statMu.Unlock()
	}
	if mtime > 0 {
		return m.Origin() + "/file?t=" + tok + "&v=" + strconv.FormatInt(mtime, 10)
	}
	return m.Origin() + "/file?t=" + tok
}

// InvalidatePath drops cached stat metadata for a file overwritten in place by tulai.
func (m *MediaHandler) InvalidatePath(p string) {
	if m == nil || strings.TrimSpace(p) == "" {
		return
	}
	if !filepath.IsAbs(p) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
	}
	p = filepath.Clean(p)
	m.statMu.Lock()
	delete(m.statCache, p)
	m.statMu.Unlock()
}

// DrawerFrameURL returns the versioned URL for the live CDP browser drawer frame.
func (m *MediaHandler) DrawerFrameURL(ver uint64) string {
	if ver == 0 {
		return ""
	}
	return fmt.Sprintf("%s/drawer/frame?v=%d", m.Origin(), ver)
}

// EditOrigURL returns the versioned URL for the image editor's selected source image.
func (m *MediaHandler) EditOrigURL(ver uint64) string {
	if ver == 0 {
		return ""
	}
	return fmt.Sprintf("%s/edit/orig?v=%d", m.Origin(), ver)
}

// EditPreviewURL returns the versioned URL for the image editor's processed preview.
func (m *MediaHandler) EditPreviewURL(ver uint64) string {
	if ver == 0 {
		return ""
	}
	return fmt.Sprintf("%s/edit/preview?v=%d", m.Origin(), ver)
}

// BrandIconURL returns the URL for the embedded application icon PNG.
func (m *MediaHandler) BrandIconURL() string {
	return m.Origin() + "/brand-icon"
}

func (m *MediaHandler) registerToken(cleanPath string) string {
	m.tokenMu.RLock()
	if tok, ok := m.pathToToken[cleanPath]; ok {
		m.tokenMu.RUnlock()
		return tok
	}
	m.tokenMu.RUnlock()

	var raw [16]byte
	_, _ = rand.Read(raw[:])
	tok := hex.EncodeToString(raw[:])

	m.tokenMu.Lock()
	defer m.tokenMu.Unlock()
	if existing, ok := m.pathToToken[cleanPath]; ok {
		return existing
	}
	if len(m.tokenOrder) >= mediaMaxTokens {
		evict := m.tokenOrder[0]
		m.tokenOrder = m.tokenOrder[1:]
		if oldPath, ok := m.tokenToPath[evict]; ok {
			delete(m.tokenToPath, evict)
			delete(m.pathToToken, oldPath)
		}
	}
	m.pathToToken[cleanPath] = tok
	m.tokenToPath[tok] = cleanPath
	m.tokenOrder = append(m.tokenOrder, tok)
	return tok
}

func (m *MediaHandler) lookupToken(tok string) (string, bool) {
	if tok == "" {
		return "", false
	}
	m.tokenMu.RLock()
	p, ok := m.tokenToPath[tok]
	m.tokenMu.RUnlock()
	return p, ok
}

// ServeHTTP handles tulaimedia custom scheme requests.
func (m *MediaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Allow cross-origin canvas/WebGL texture uploads across MyGo WebView origins
	// (WKWebView custom scheme, Windows http://tulaimedia.localhost, Vite dev server).
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	switch r.URL.Path {
	case "/file":
		m.serveFile(w, r)
	case "/drawer/frame":
		m.serveDrawerFrame(w, r)
	case "/edit/orig":
		m.serveEditOrig(w, r)
	case "/edit/backdrop":
		data, err := imageedit.Backdrop(r.URL.Query().Get("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	case "/edit/filters":
		m.serveFilterSheet(w, r)
	case "/edit/preview":
		m.serveEditPreview(w, r)
	case "/brand-icon":
		m.serveBrandIcon(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (m *MediaHandler) serveFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tok := strings.TrimSpace(q.Get("t"))
	absPath, ok := m.lookupToken(tok)
	if !ok {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	if !isAllowedMediaExt(ext) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	st, err := os.Stat(absPath)
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	mtime := st.ModTime().UnixNano()
	vParam := strings.TrimSpace(q.Get("v"))
	cacheHeader := "private, max-age=60"
	if vParam != "" && vParam == strconv.FormatInt(mtime, 10) {
		cacheHeader = "private, max-age=31536000, immutable"
	}

	maxW, _ := strconv.Atoi(strings.TrimSpace(q.Get("w")))
	if maxW > mediaThumbMaxWidth {
		maxW = mediaThumbMaxWidth
	}
	if maxW > 0 && ext != ".svg" && ext != ".ico" {
		m.serveThumbnail(w, r, absPath, mtime, maxW, cacheHeader)
		return
	}

	// Full-resolution serving: transcode BMP if needed; serve standard web formats directly.
	if ext == ".bmp" {
		data, err := os.ReadFile(absPath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		img, err := imageedit.Load(data)
		if err != nil {
			http.Error(w, "decode failed", http.StatusInternalServerError)
			return
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			http.Error(w, "encode failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", cacheHeader)
		http.ServeContent(w, r, st.Name()+".png", st.ModTime(), bytes.NewReader(buf.Bytes()))
		return
	}

	f, err := os.Open(absPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	if ct := mediaContentType(ext); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", cacheHeader)
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

func (m *MediaHandler) serveThumbnail(w http.ResponseWriter, r *http.Request, absPath string, mtime int64, maxW int, cacheHeader string) {
	key := thumbCacheKey{path: absPath, mtime: mtime, width: maxW}
	if ct, data, ok := m.getThumbCache(key); ok {
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", cacheHeader)
		http.ServeContent(w, r, filepath.Base(absPath), time.Unix(0, mtime), bytes.NewReader(data))
		return
	}

	// Singleflight: coalesce concurrent requests for the exact same thumbnail.
	m.thumbMu.Lock()
	if el, ok := m.thumbIndex[key]; ok {
		m.thumbLRU.MoveToFront(el)
		entry := el.Value.(*thumbCacheEntry)
		ct, data := entry.contentType, entry.data
		m.thumbMu.Unlock()
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", cacheHeader)
		http.ServeContent(w, r, filepath.Base(absPath), time.Unix(0, mtime), bytes.NewReader(data))
		return
	}
	if call, ok := m.thumbInflight[key]; ok {
		m.thumbMu.Unlock()
		select {
		case <-call.done:
		case <-r.Context().Done():
			return
		}
		m.writeThumbResult(w, r, absPath, mtime, cacheHeader, call)
		return
	}
	call := &thumbInflightCall{done: make(chan struct{})}
	m.thumbInflight[key] = call
	m.thumbMu.Unlock()

	defer func() {
		m.thumbMu.Lock()
		if m.thumbInflight[key] == call {
			delete(m.thumbInflight, key)
		}
		m.thumbMu.Unlock()
		close(call.done)
	}()

	select {
	case m.decodeSem <- struct{}{}:
		defer func() { <-m.decodeSem }()
	case <-r.Context().Done():
		call.err = r.Context().Err()
		return
	}

	// Check persistent disk thumbnail cache before decoding the full 2K/4K image.
	if ct, data, ok := m.loadDiskThumb(key); ok {
		call.contentType = ct
		call.data = data
		m.putThumbCache(key, ct, data)
		m.writeThumbResult(w, r, absPath, mtime, cacheHeader, call)
		return
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		call.notFound = true
		http.NotFound(w, r)
		return
	}
	src, err := imageedit.DecodeImage(raw)
	if err != nil {
		call.rawFallback = raw
		m.writeThumbResult(w, r, absPath, mtime, cacheHeader, call)
		return
	}

	ct, encoded, err := encodeThumbnail(src, maxW)
	if err != nil {
		call.err = err
		http.Error(w, "thumbnail encode failed", http.StatusInternalServerError)
		return
	}
	call.contentType = ct
	call.data = encoded
	m.putThumbCache(key, ct, encoded)
	m.saveDiskThumb(key, ct, encoded)
	m.writeThumbResult(w, r, absPath, mtime, cacheHeader, call)
}

func (m *MediaHandler) diskThumbPath(key thumbCacheKey) (jpgPath, pngPath string) {
	if m.diskThumbDir == "" {
		return "", ""
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d", key.path, key.mtime, key.width)))
	name := hex.EncodeToString(sum[:16])
	base := filepath.Join(m.diskThumbDir, name)
	return base + ".jpg", base + ".png"
}

func (m *MediaHandler) loadDiskThumb(key thumbCacheKey) (string, []byte, bool) {
	jpgPath, pngPath := m.diskThumbPath(key)
	if jpgPath == "" {
		return "", nil, false
	}
	if data, err := os.ReadFile(jpgPath); err == nil && len(data) > 0 {
		return "image/jpeg", data, true
	}
	if data, err := os.ReadFile(pngPath); err == nil && len(data) > 0 {
		return "image/png", data, true
	}
	return "", nil, false
}

func (m *MediaHandler) saveDiskThumb(key thumbCacheKey, contentType string, data []byte) {
	if m.diskThumbDir == "" || len(data) == 0 || len(data) > mediaThumbCacheMax/4 {
		return
	}
	jpgPath, pngPath := m.diskThumbPath(key)
	target := jpgPath
	if contentType == "image/png" {
		target = pngPath
	}
	if err := os.MkdirAll(m.diskThumbDir, 0o755); err != nil {
		return
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, target)
}

func (m *MediaHandler) writeThumbResult(w http.ResponseWriter, r *http.Request, absPath string, mtime int64, cacheHeader string, call *thumbInflightCall) {
	if call.notFound {
		http.NotFound(w, r)
		return
	}
	if len(call.rawFallback) > 0 {
		ext := strings.ToLower(filepath.Ext(absPath))
		if ct := mediaContentType(ext); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Cache-Control", cacheHeader)
		http.ServeContent(w, r, filepath.Base(absPath), time.Unix(0, mtime), bytes.NewReader(call.rawFallback))
		return
	}
	if call.err != nil || len(call.data) == 0 {
		http.Error(w, "thumbnail encode failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", call.contentType)
	w.Header().Set("Cache-Control", cacheHeader)
	http.ServeContent(w, r, filepath.Base(absPath), time.Unix(0, mtime), bytes.NewReader(call.data))
}

func downscaleAreaOpaqueRGBA(src image.Image, dw, dh int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	var (
		srcRGBA  *image.RGBA
		srcNRGBA *image.NRGBA
		srcYCbCr *image.YCbCr
		xShift   uint
		yShift   uint
	)
	switch s := src.(type) {
	case *image.RGBA:
		srcRGBA = s
	case *image.NRGBA:
		srcNRGBA = s
	case *image.YCbCr:
		switch s.SubsampleRatio {
		case image.YCbCrSubsampleRatio444:
			xShift, yShift = 0, 0
		case image.YCbCrSubsampleRatio422:
			xShift, yShift = 1, 0
		case image.YCbCrSubsampleRatio420:
			xShift, yShift = 1, 1
		case image.YCbCrSubsampleRatio440:
			xShift, yShift = 0, 1
		case image.YCbCrSubsampleRatio411:
			xShift, yShift = 2, 0
		case image.YCbCrSubsampleRatio410:
			xShift, yShift = 2, 1
		default:
			return nil
		}
		srcYCbCr = s
	default:
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	x0s := make([]int, dw)
	x1s := make([]int, dw)
	for dx := 0; dx < dw; dx++ {
		x0 := dx * sw / dw
		x1 := (dx + 1) * sw / dw
		if x1 <= x0 {
			x1 = x0 + 1
		}
		x0s[dx], x1s[dx] = x0, x1
	}
	workers := min(runtime.GOMAXPROCS(0), 8, max(1, dh/16))
	rowsPer := (dh + workers - 1) / workers
	var wg sync.WaitGroup
	for wi := 0; wi < workers; wi++ {
		dy0 := wi * rowsPer
		if dy0 >= dh {
			break
		}
		dy1 := min(dh, dy0+rowsPer)
		wg.Add(1)
		go func(dy0, dy1 int) {
			defer wg.Done()
			for dy := dy0; dy < dy1; dy++ {
				y0 := dy * sh / dh
				y1 := (dy + 1) * sh / dh
				if y1 <= y0 {
					y1 = y0 + 1
				}
				dRow := dst.Pix[dy*dst.Stride : dy*dst.Stride+dw*4]
				for dx := 0; dx < dw; dx++ {
					x0, x1 := x0s[dx], x1s[dx]
					var sr, sg, sb uint32
					cnt := uint32((y1 - y0) * (x1 - x0))
					if srcYCbCr != nil {
						cxBase := srcYCbCr.Rect.Min.X >> xShift
						bxMin := b.Min.X
						for y := y0; y < y1; y++ {
							sy := b.Min.Y + y
							cy := (sy >> yShift) - (srcYCbCr.Rect.Min.Y >> yShift)
							cbRow := srcYCbCr.Cb[cy*srcYCbCr.CStride:]
							crRow := srcYCbCr.Cr[cy*srcYCbCr.CStride:]
							yRow := srcYCbCr.Y[(sy-srcYCbCr.Rect.Min.Y)*srcYCbCr.YStride+(bxMin-srcYCbCr.Rect.Min.X):]
							for x := x0; x < x1; x++ {
								ci := ((bxMin + x) >> xShift) - cxBase
								yy1 := int32(yRow[x]) * 0x10101
								cb1 := int32(cbRow[ci]) - 128
								cr1 := int32(crRow[ci]) - 128
								ri := yy1 + 91881*cr1
								if uint32(ri)&0xff000000 == 0 {
									ri >>= 16
								} else {
									ri = ^(ri >> 31)
								}
								gi := yy1 - 22554*cb1 - 46802*cr1
								if uint32(gi)&0xff000000 == 0 {
									gi >>= 16
								} else {
									gi = ^(gi >> 31)
								}
								bi := yy1 + 116130*cb1
								if uint32(bi)&0xff000000 == 0 {
									bi >>= 16
								} else {
									bi = ^(bi >> 31)
								}
								sr += uint32(uint8(ri))
								sg += uint32(uint8(gi))
								sb += uint32(uint8(bi))
							}
						}
					} else {
						var pix []byte
						var stride int
						var rMinX, rMinY int
						if srcRGBA != nil {
							pix, stride, rMinX, rMinY = srcRGBA.Pix, srcRGBA.Stride, srcRGBA.Rect.Min.X, srcRGBA.Rect.Min.Y
						} else {
							pix, stride, rMinX, rMinY = srcNRGBA.Pix, srcNRGBA.Stride, srcNRGBA.Rect.Min.X, srcNRGBA.Rect.Min.Y
						}
						for y := y0; y < y1; y++ {
							rowOff := (b.Min.Y+y-rMinY)*stride + (b.Min.X-rMinX)*4
							for x := x0; x < x1; x++ {
								i := rowOff + x*4
								sr += uint32(pix[i])
								sg += uint32(pix[i+1])
								sb += uint32(pix[i+2])
							}
						}
					}
					di := dx * 4
					dRow[di] = uint8(sr / cnt)
					dRow[di+1] = uint8(sg / cnt)
					dRow[di+2] = uint8(sb / cnt)
					dRow[di+3] = 255
				}
			}
		}(dy0, dy1)
	}
	wg.Wait()
	return dst
}

func isGuaranteedOpaque(src image.Image) bool {
	switch src.(type) {
	case *image.YCbCr, *image.Gray, *image.Gray16, *image.CMYK:
		return true
	}
	return false
}

func encodeThumbnail(src image.Image, maxW int) (string, []byte, error) {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	opaque := isGuaranteedOpaque(src)
	if !opaque {
		opaque = !hasTranslucentPixels(src)
	}
	var img image.Image = src
	if sw > maxW && maxW > 0 {
		dw := maxW
		dh := max(1, int(float64(sh)*float64(dw)/float64(sw)+0.5))
		if opaque && sw >= dw*2 && sh >= dh*2 {
			if fastDst := downscaleAreaOpaqueRGBA(src, dw, dh); fastDst != nil {
				img = fastDst
				goto encode
			}
		}
		var scaler xdraw.Interpolator = xdraw.BiLinear
		if sw > maxW*2 {
			scaler = xdraw.ApproxBiLinear
		}
		if opaque {
			// Render opaque thumbnails directly into *image.RGBA so stdlib jpeg.Encode
			// takes its zero-alloc fast path instead of boxing color.NRGBA per pixel.
			dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
			scaler.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
			img = dst
		} else {
			dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
			scaler.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
			img = dst
		}
	}

encode:

	if !opaque && hasTranslucentPixels(img) {
		var pngBuf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&pngBuf, img); err == nil && pngBuf.Len() <= mediaThumbPNGCutoff {
			return "image/png", pngBuf.Bytes(), nil
		}
		// Composite onto white before JPEG encoding so transparent regions don't turn black.
		img = flattenAlphaWhite(img)
	} else if n, ok := img.(*image.NRGBA); ok {
		// Safe zero-copy view: confirmed opaque alpha==255.
		img = &image.RGBA{Pix: n.Pix, Stride: n.Stride, Rect: n.Rect}
	}

	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 82}); err != nil {
		return "", nil, err
	}
	return "image/jpeg", jpgBuf.Bytes(), nil
}

func hasTranslucentPixels(img image.Image) bool {
	if op, ok := img.(interface{ Opaque() bool }); ok && op.Opaque() {
		return false
	}
	switch typed := img.(type) {
	case *image.NRGBA:
		pix := typed.Pix
		step := 4
		if len(pix) > 40000 {
			step = 16
		}
		for i := 3; i < len(pix); i += step {
			if pix[i] < 250 {
				return true
			}
		}
		return false
	case *image.RGBA:
		pix := typed.Pix
		step := 4
		if len(pix) > 40000 {
			step = 16
		}
		for i := 3; i < len(pix); i += step {
			if pix[i] < 250 {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func flattenAlphaWhite(img image.Image) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, xdraw.Src)
	xdraw.Draw(dst, dst.Bounds(), img, b.Min, xdraw.Over)
	return dst
}

func (m *MediaHandler) getThumbCache(key thumbCacheKey) (string, []byte, bool) {
	m.thumbMu.Lock()
	defer m.thumbMu.Unlock()
	el, ok := m.thumbIndex[key]
	if !ok {
		return "", nil, false
	}
	m.thumbLRU.MoveToFront(el)
	entry := el.Value.(*thumbCacheEntry)
	return entry.contentType, entry.data, true
}

func (m *MediaHandler) putThumbCache(key thumbCacheKey, contentType string, data []byte) {
	size := int64(len(data))
	if size == 0 || size > mediaThumbCacheMax/4 {
		return
	}
	m.thumbMu.Lock()
	defer m.thumbMu.Unlock()
	if el, ok := m.thumbIndex[key]; ok {
		entry := el.Value.(*thumbCacheEntry)
		m.thumbBytes -= int64(len(entry.data))
		entry.contentType = contentType
		entry.data = data
		m.thumbBytes += size
		m.thumbLRU.MoveToFront(el)
	} else {
		el := m.thumbLRU.PushFront(&thumbCacheEntry{key: key, contentType: contentType, data: data})
		m.thumbIndex[key] = el
		m.thumbBytes += size
	}
	for m.thumbBytes > mediaThumbCacheMax && m.thumbLRU.Len() > 0 {
		back := m.thumbLRU.Back()
		entry := back.Value.(*thumbCacheEntry)
		m.thumbBytes -= int64(len(entry.data))
		delete(m.thumbIndex, entry.key)
		m.thumbLRU.Remove(back)
	}
}

func (m *MediaHandler) serveDrawerFrame(w http.ResponseWriter, r *http.Request) {
	if m.app == nil {
		http.NotFound(w, r)
		return
	}
	data := m.app.currentDrawerFrame()
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (m *MediaHandler) serveEditOrig(w http.ResponseWriter, r *http.Request) {
	if m.app == nil {
		http.NotFound(w, r)
		return
	}
	p := m.app.currentEditOrigPath()
	if p == "" {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(p))
	if !isAllowedMediaExt(ext) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if ext == ".bmp" {
		raw, err := os.ReadFile(p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		img, err := imageedit.Load(raw)
		if err != nil {
			http.Error(w, "decode failed", http.StatusInternalServerError)
			return
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			http.Error(w, "encode failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(buf.Bytes())
		}
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	if ct := mediaContentType(ext); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

func (m *MediaHandler) serveFilterSheet(w http.ResponseWriter, r *http.Request) {
	if m.app == nil || len(r.URL.RawQuery) > 3000 {
		http.NotFound(w, r)
		return
	}
	var data []byte
	if path := m.app.currentEditOrigPath(); path != "" {
		if !isAllowedMediaExt(filepath.Ext(path)) {
			http.NotFound(w, r)
			return
		}
		var err error
		data, err = os.ReadFile(path)
		if err != nil || len(data) == 0 {
			http.NotFound(w, r)
			return
		}
	}
	sheet, err := imageedit.FilterSheet(r.Context(), data, strings.Split(r.URL.Query().Get("names"), ","))
	if err != nil {
		http.Error(w, "filter preview unavailable", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=60")
	if r.Method != http.MethodHead {
		_ = jpeg.Encode(w, sheet, &jpeg.Options{Quality: 92})
	}
}

func (m *MediaHandler) serveEditPreview(w http.ResponseWriter, r *http.Request) {
	if m.app == nil {
		http.NotFound(w, r)
		return
	}
	data := m.app.currentEditPreviewJPEG()
	if len(data) == 0 {
		m.serveEditOrig(w, r)
		return
	}
	mime := "image/jpeg"
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		mime = "image/png"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (m *MediaHandler) serveBrandIcon(w http.ResponseWriter, r *http.Request) {
	data := getAppIconData()
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func isAllowedMediaExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".avif", ".svg", ".ico":
		return true
	default:
		return false
	}
}

func mediaContentType(ext string) string {
	switch strings.ToLower(ext) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	default:
		return ""
	}
}
