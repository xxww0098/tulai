package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSiteRoutesIntegrityAndOrdering(t *testing.T) {
	if len(siteRoutes) == 0 {
		t.Fatal("siteRoutes must not be empty")
	}
	seen := make(map[string]int, len(siteRoutes))
	for i, r := range siteRoutes {
		if r.name == "" {
			t.Fatalf("siteRoutes[%d] has empty name", i)
		}
		if prev, dup := seen[r.name]; dup {
			t.Fatalf("duplicate siteRoute name %q at indices %d and %d", r.name, prev, i)
		}
		seen[r.name] = i
		if r.match == nil {
			t.Fatalf("siteRoutes[%d] (%s) has nil match", i, r.name)
		}
		if r.discover == nil {
			t.Fatalf("siteRoutes[%d] (%s) has nil discover", i, r.name)
		}
	}

	orderPairs := [][2]string{
		{"qzone_personal_owner", "qzone_group_album"},
		{"qzone_personal_album_detail", "qzone_group_album"},
		{"qzone_group_album_list", "qzone_group_album"},
		{"bing_image_detail", "bing_image_search"},
		{"1688_album_list", "1688_offer"},
		{"1688_album_detail", "1688_offer"},
		{"500px_china", "500px"},
		{"twitter_status", "twitter_profile"},
		{"twitter_profile_media", "twitter_profile"},
		{"temu_search", "temu_product"},
	}
	for _, pair := range orderPairs {
		a, okA := seen[pair[0]]
		b, okB := seen[pair[1]]
		if !okA || !okB {
			t.Fatalf("missing expected route in pair %v: okA=%v okB=%v", pair, okA, okB)
		}
		if a >= b {
			t.Fatalf("route %q (%d) must precede %q (%d)", pair[0], a, pair[1], b)
		}
	}
}

func TestDiscoverQzonePrechecksAndFallbacks(t *testing.T) {
	noNetGetter := GetterFunc(func(_ context.Context, rawURL string, _ func(*http.Request)) (*Response, error) {
		return nil, fmt.Errorf("unexpected network request for %s", rawURL)
	})

	d, err := Discover(context.Background(), noNetGetter, "https://user.qzone.qq.com/12345/photo", 1)
	if !d.IsPage || err == nil || err.Error() != "QQ 空间相册请使用下载浏览器登录后采集" {
		t.Fatalf("qzone personal precheck = %+v, err = %v", d, err)
	}
	d, err = Discover(context.Background(), noNetGetter, "https://user.qzone.qq.com/12345/photo/V10001abc", 1)
	if !d.IsPage || err == nil || err.Error() != "QQ 空间单相册详情暂不支持，请打开相册列表后重试" {
		t.Fatalf("qzone album detail precheck = %+v, err = %v", d, err)
	}

	// Verify a fallbackWebsite route (bing_image_search) falls back to discoverWebsite
	// when the search extractor errors with zero items.
	bingFallbackGetter := GetterFunc(func(_ context.Context, rawURL string, _ func(*http.Request)) (*Response, error) {
		u, _ := url.Parse(rawURL)
		if strings.Contains(u.Path, "/images/async") {
			return nil, errors.New("search async failed")
		}
		return &Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/html; charset=utf-8"}},
			FinalURL:   rawURL,
			Body:       io.NopCloser(strings.NewReader(`<html><img src="/fallback-bing.jpg"></html>`)),
		}, nil
	})
	d, err = Discover(context.Background(), bingFallbackGetter, "https://www.bing.com/images/search?q=cat", 1)
	if !d.IsPage || len(d.Items) != 1 || d.Items[0].URL != "https://www.bing.com/fallback-bing.jpg" || err == nil {
		t.Fatalf("bing fallback = %+v, err = %v", d, err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<img src="/fallback.jpg">`)
	}))
	defer srv.Close()
	d, err = Discover(context.Background(), NewHTTPGetter(""), srv.URL, 1)
	if err != nil || !d.IsPage || len(d.Items) != 1 {
		t.Fatalf("default website discovery = %+v, err = %v", d, err)
	}
}
