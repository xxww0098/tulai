package download

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/xxww0098/tulai/internal/fingerprint"
)

type renderedSnapshot struct {
	URL        string   `json:"url"`
	Status     int      `json:"status"`
	ReadyState string   `json:"readyState"`
	Title      string   `json:"title"`
	Base       string   `json:"base"`
	HTML       []string `json:"html"`
	Current    []string `json:"current"`
	Background []string `json:"background"`
	ScrollY    float64  `json:"scrollY"`
	Height     float64  `json:"height"`
	Viewport   float64  `json:"viewport"`
	Truncated  bool     `json:"truncated"`
	TooLarge   bool     `json:"tooLarge"`
}

// shortcut: each snapshot examines at most 10,000 elements and 8 MiB of markup;
// add configurable bounds when larger pages must be fully scanned.
const renderedSnapshotScript = `(() => {
  const navigation = performance.getEntriesByType("navigation")[0];
  const status = navigation && navigation.name.split("#")[0] === location.href.split("#")[0] ? navigation.responseStatus : 0;
  const html = [document.documentElement ? document.documentElement.outerHTML : ""];
  const current = [], background = [], roots = [document];
  let count = 0, truncated = false, total = html[0].length;
  for (let i = 0; i < roots.length && !truncated; i++) {
    const root = roots[i];
    if (i) { const text = root.innerHTML || ""; total += text.length; html.push(text); }
    if (total > 8388608) return {url:location.href, status, readyState:document.readyState, tooLarge:true};
    for (const element of root.querySelectorAll("*")) {
      if (++count > 10000) { truncated = true; break; }
      if (element.shadowRoot) roots.push(element.shadowRoot);
      if (element instanceof HTMLImageElement && element.currentSrc) current.push(element.currentSrc);
      try { const value = getComputedStyle(element).backgroundImage; if (value && value !== "none") background.push(value); } catch (_) {}
    }
  }
  const body = document.body, root = document.documentElement;
  return {url:location.href,status,readyState:document.readyState,title:document.title,base:document.baseURI,html,current,background,
    scrollY:window.scrollY,height:Math.max(root ? root.scrollHeight : 0, body ? body.scrollHeight : 0),
    viewport:window.innerHeight,truncated};
})()`

// shortcut: only the current page and at most eight viewport scrolls are
// examined; add task-configurable crawling when deeper rendered pages are needed.
const maxRenderedScrolls = 8

func renderedAccessSite(target *url.URL) string {
	switch {
	case isZhihuPage(target):
		return "知乎"
	case isBehanceProject(target), isBehanceProfile(target):
		return "Behance"
	default:
		return ""
	}
}

func (s *RenderedSession) captureSnapshot(ctx context.Context, start *url.URL, waitForAccess bool) (renderedSnapshot, error) {
	var snapshot renderedSnapshot
	var deadline time.Time
	for {
		var current renderedSnapshot
		err := s.run(ctx, fingerprint.Evaluate(renderedSnapshotScript, &current))
		if err == nil {
			snapshot = current
		}
		recovering := !deadline.IsZero() && snapshot.ReadyState == "loading"
		if !waitForAccess || (snapshot.Status != http.StatusForbidden && !recovering) {
			return snapshot, err
		}
		target, parseErr := crawlInputURL(snapshot.URL)
		if parseErr != nil || !sameRenderedSite(start, target) || renderedAccessSite(target) == "" {
			return snapshot, err
		}
		if deadline.IsZero() {
			deadline = time.Now().Add(6 * time.Second)
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return snapshot, err
		}
		if err := Wait(ctx, min(remaining, 400*time.Millisecond)); err != nil {
			return snapshot, err
		}
	}
}

type renderedPreservedRule struct {
	match   func(*url.URL) bool
	message string
}

// preservedSimpleSites covers sites whose rendered-navigation guard is strictly
// "origin matched predicate && current page no longer matches predicate".
var preservedSimpleSites = []renderedPreservedRule{
	{isAlibabaProduct, "阿里巴巴国际站商品页面已跳转，可能需要登录或安全验证"},
	{isDouyinProduct, "抖音商品页面已跳转，可能需要登录或安全验证"},
	{isYouzanProduct, "有赞商品页面已跳转，可能需要登录或安全验证"},
	{isIMDbPage, "IMDb 页面已跳转，可能需要登录或安全验证"},
	{func(u *url.URL) bool { return isSinaBlogArticle(u) || isSinaBlogList(u) }, "新浪博客文章已跳转，可能需要登录或安全验证"},
	{isDHgateProduct, "敦煌网商品页面已跳转，可能需要登录或安全验证"},
	{isWeidianProduct, "微店商品页面已跳转，可能需要登录或安全验证"},
	{isYupooPage, "又拍页面已跳转，可能需要登录或安全验证"},
	{isZOLPage, "中关村在线图片页已跳转，可能需要登录或安全验证"},
	{isAutohomePhoto, "汽车之家图片页已跳转，可能需要登录或安全验证"},
	{isMadeInChinaProduct, "中国制造网商品页面已跳转，可能需要登录或安全验证"},
	{isDangdangProduct, "当当商品页面已跳转，可能需要登录或安全验证"},
	{isVIPProduct, "唯品会商品页面已跳转，可能需要登录或安全验证"},
	{isSogouImageSearch, "搜狗图片页面已跳转，可能需要安全验证"},
	{isOzonProduct, "Ozon 商品页面已跳转，可能需要登录或安全验证"},
	{isSOImageSearch, "360 图片页面已跳转，可能需要安全验证"},
}

var preservedPostAuthSites = []renderedPreservedRule{
	{isUnsplashPage, "Unsplash 页面已跳转，可能需要登录或安全验证"},
	{isYanxuanProduct, "网易严选商品页面已跳转，可能需要登录或安全验证"},
	{isJJsHouseProduct, "JJ's House 商品页面已跳转，可能需要登录或安全验证"},
	{isBaijiahaoPage, "百家号页面已跳转，可能需要登录或安全验证"},
	{isToutiaoArticle, "今日头条文章已跳转，可能需要登录或安全验证"},
	{func(u *url.URL) bool { return isAicaigouProduct(u) || isAicaigouShop(u) }, "爱采购页面已跳转，可能需要登录或安全验证"},
	{isRajceAlbum, "Rajče 相册已跳转，可能需要登录或安全验证"},
}

var preservedTailSites = []renderedPreservedRule{
	{isSpoonflowerPage, "Spoonflower 页面已跳转，可能需要登录或安全验证"},
	{isMogujieProduct, "蘑菇街商品页面已跳转，可能已下架或需要安全验证"},
	{isCNUWork, "CNU 作品页面已跳转，可能需要登录或安全验证"},
}

var preservedMidSites = []renderedPreservedRule{
	{isYandePage, "yande.re 页面已跳转，可能需要登录或安全验证"},
	{isSuningProduct, "苏宁商品页面已跳转，可能需要登录或安全验证"},
	{isYiwugouProduct, "义乌购商品页面已跳转，可能需要登录或安全验证"},
	{isCtripAlbum, "携程相册页面已跳转，可能需要登录或安全验证"},
	{isGoooodPage, "谷德页面已跳转，可能需要登录或安全验证"},
	{isFangAlbum, "房天下相册已跳转，可能需要登录或安全验证"},
	{isArchDailyPage, "ArchDaily 页面已跳转，可能需要登录或安全验证"},
	{isPhotoplusPage, "Photoplus 活动页面已跳转，可能需要登录或安全验证"},
	{isWSYProduct, "网商园商品页面已跳转，可能需要登录或安全验证"},
	{isPexelsPhoto, "Pexels 图片页面已跳转，可能需要登录或安全验证"},
	{isTemuProduct, "TEMU 商品页面已跳转，可能需要登录或安全验证"},
	{isSheinProduct, "SHEIN 商品页面已跳转，可能需要登录或安全验证"},
	{isGelbooruPage, "Gelbooru 页面已跳转，可能需要登录或安全验证"},
	{isXianyuItem, "闲鱼商品页面已跳转，可能需要登录或安全验证"},
	{isDewuProduct, "得物商品页面已跳转，可能需要登录或安全验证"},
}

var preservedPostPailixiangSites = []renderedPreservedRule{
	{isPailixiangPage, "拍立享活动页面已跳转，可能需要登录或安全验证"},
	{isWikiArtAuthor, "WikiArt 作者页面已跳转，可能需要登录或安全验证"},
	{isKuaishouPost, "快手作品页面已跳转，可能需要登录或安全验证"},
}

var preservedPostAlltuuSites = []renderedPreservedRule{
	{isDouyinContent, "抖音作品页面已跳转，可能需要登录或安全验证"},
	{isIssuuDocument, "Issuu 文档页面已跳转，可能需要登录或访问授权"},
	{isHouzzProject, "Houzz 项目页面已跳转，可能需要登录或安全验证"},
}

func checkPreservedSites(originStart, page *url.URL, rules []renderedPreservedRule) error {
	for _, rule := range rules {
		if rule.match(originStart) && !rule.match(page) {
			return errors.New(rule.message)
		}
	}
	return nil
}

// validateRenderedPage checks whether the current browser URL drifted off-target
// or landed on a verification/unsupported page. It may return a ready Discovery
// early for direct non-HTML delegates (e.g. NetEase photo).
func (s *RenderedSession) validateRenderedPage(ctx context.Context, originStart, page *url.URL, status int) (Discovery, bool, error) {
	result := Discovery{IsPage: true}
	if isPinterestSearch(originStart) && !pinterestSameSearch(originStart, page) {
		return result, false, errors.New("Pinterest 搜索已跳转或查询条件发生变化，请在下载浏览器中返回目标搜索结果")
	}
	if isNeteasePhotoPage(originStart) {
		found, err := discoverNeteasePhoto(ctx, s.Getter(), originStart)
		return found, true, err
	}
	if googleVerificationPage(page) {
		return result, false, errors.New("Google 要求安全验证，请在下载浏览器中完成验证后重试")
	}
	if isBingImageDetail(originStart) && !bingDetailSameRequest(originStart, page) {
		return result, false, errors.New("Bing 单图页面已跳转或搜索条件发生变化")
	}
	if isTwitterProfileMedia(originStart) {
		return result, false, errors.New("X 媒体页可能需要登录，当前尚未支持；请打开作者主页或单个帖子")
	}
	if isTwitterProfile(originStart) && !twitterSameProfile(originStart, page) {
		return result, false, errors.New("X 作者主页已跳转，请完成登录后重试")
	}
	if isGoogleImageSearch(originStart) && !googleImagesSameSearch(originStart, page) {
		return result, false, errors.New("Google 图片搜索已跳转或查询条件发生变化")
	}
	if isAmazonSearch(originStart) && !amazonSearchSamePage(originStart, page) {
		return result, false, errors.New("亚马逊搜索已跳转或查询条件发生变化")
	}
	if isEbaySearch(originStart) && !ebaySearchSameRequest(originStart, page) {
		return result, false, errors.New("eBay 搜索已跳转或查询条件发生变化")
	}
	if isTemuSearch(originStart) && !temuSearchSameSearch(originStart, page) {
		return result, false, errors.New("TEMU 搜索已跳转或查询条件发生变化，请完成验证后重试")
	}
	if (isTemuSearch(originStart) || isTemuHome(originStart)) && temuSearchSite(page) && isTemuVerificationPath(page.Path) {
		return result, false, errors.New("TEMU 要求安全验证，请在下载浏览器中完成后重试")
	}
	if isWechatArticle(originStart) && isWechatVerification(page) {
		return result, false, errors.New("公众号要求安全验证，请在下载浏览器中完成验证后重试")
	}
	if err := checkPreservedSites(originStart, page, preservedSimpleSites); err != nil {
		return result, false, err
	}
	if original := zhihuPageRef(originStart); original.id != "" && zhihuPageRef(page) != original {
		return result, false, errors.New("知乎页面已跳转，可能需要登录或安全验证")
	}
	if id := behanceProjectID(originStart); id != "" && behanceProjectID(page) != id {
		return result, false, errors.New("Behance 作品已跳转，可能需要登录或安全验证")
	}
	if route := tuchongRouteOf(originStart); route.site != "" && tuchongRouteOf(page) != route {
		return result, false, errors.New("图虫作品或作者页面已跳转，可能需要登录或安全验证")
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		if site := renderedAccessSite(page); site != "" {
			st := &HTTPStatusError{URL: page.String(), StatusCode: status}
			return result, false, fmt.Errorf("%s页面访问受限，请在下载浏览器中完成登录或验证并确认内容可见: %w", site, st)
		}
	}
	if err := checkPreservedSites(originStart, page, preservedPostAuthSites); err != nil {
		return result, false, err
	}
	if isRajceProfile(page) {
		return result, false, rajceProfileUnsupported()
	}
	if err := checkPreservedSites(originStart, page, preservedTailSites); err != nil {
		return result, false, err
	}
	if isCNUUser(page) {
		return result, false, cnuUserUnsupported()
	}
	if err := checkPreservedSites(originStart, page, preservedMidSites); err != nil {
		return result, false, err
	}
	if pailixiangLegacy(originStart) {
		return result, false, errors.New("拍立享旧版相册暂不支持，请使用当前公开活动链接")
	}
	if err := checkPreservedSites(originStart, page, preservedPostPailixiangSites); err != nil {
		return result, false, err
	}
	if isAlltuuAlbum(originStart) || isAlltuuAlbum(page) {
		return result, false, alltuuUnsupported()
	}
	if err := checkPreservedSites(originStart, page, preservedPostAlltuuSites); err != nil {
		return result, false, err
	}
	if kind, id := mihuashiRef(originStart); kind != "" {
		currentKind, currentID := mihuashiRef(page)
		if kind != currentKind || id != currentID {
			return result, false, errors.New("米画师页面已跳转，作品内容暂无法确认")
		}
	}
	if isLightInTheBoxProduct(originStart) && !isLightInTheBoxProduct(page) {
		return result, false, errors.New("兰亭商品页面已跳转，可能需要登录或安全验证")
	}
	if (isOnexPhoto(originStart) || isOnexGallery(originStart)) && !isOnexPhoto(page) && !isOnexGallery(page) {
		return result, false, errors.New("1x 作品页面已跳转，可能需要登录或安全验证")
	}
	if (isPhotography35Photo(originStart) || isPhotography35Author(originStart)) && !isPhotography35Photo(page) && !isPhotography35Author(page) {
		return result, false, errors.New("35photo 页面已跳转，可能需要登录或安全验证")
	}
	if isPconlinePhoto(originStart) && !isPconlinePhoto(page) {
		return result, false, errors.New("摄影部落作品页面已跳转，可能需要登录或安全验证")
	}
	if isImgsrcPage(originStart) && (!isImgsrcPage(page) || imgsrcPageRef(originStart).owner != imgsrcPageRef(page).owner) {
		return result, false, errors.New("ImgSrc 相册页面已跳转，可能需要访问授权")
	}
	if isMtimePage(originStart) && (mtimePageRef(originStart).kind != mtimePageRef(page).kind || mtimePageRef(originStart).id != mtimePageRef(page).id) {
		return result, false, errors.New("时光网图片页面已跳转")
	}
	if kind, id := animePicturesRoute(originStart); kind != "" {
		currentKind, currentID := animePicturesRoute(page)
		if kind != currentKind || id != currentID || (kind == "search" && !animePicturesSameSearch(originStart, page, false)) {
			return result, false, errors.New("Anime-Pictures 页面已跳转或搜索条件已变化")
		}
	}
	if start := faPageRef(originStart); start.kind != "" {
		current := faPageRef(page)
		if (start.kind == "photo" && (current.kind != "photo" || start.id != current.id)) ||
			(start.kind != "photo" && (current.kind == "photo" || !strings.EqualFold(start.author, current.author))) {
			return result, false, errors.New("Fur Affinity 页面已跳转到其他作品或作者")
		}
	}
	if product, sku := gomeProductRef(originStart); product != "" {
		currentProduct, currentSKU := gomeProductRef(page)
		if product != currentProduct || sku != currentSKU {
			return result, false, errors.New("国美商品页面已跳转")
		}
	}
	if shop := dianpingPageRef(originStart).shop; shop != "" && shop != dianpingPageRef(page).shop {
		return result, false, errors.New("大众点评页面已跳转到其他门店")
	}
	if kind, id := nipicRoute(originStart); kind != "" {
		currentKind, currentID := nipicRoute(page)
		if kind != currentKind || id != currentID || (kind == "search" && !nipicSameSearch(originStart, page, false)) {
			return result, false, errors.New("昵图/汇图页面已跳转或搜索条件已变化")
		}
	}
	if id := qyerAlbumID(originStart); id != "" && qyerAlbumID(page) != id {
		return result, false, errors.New("穷游相册页面已跳转")
	}
	if isOnlyFansSite(originStart) {
		requested, current := onlyFansProfile(originStart), onlyFansProfile(page)
		if current == "" || (requested != "" && requested != current) {
			return result, false, errors.New("OnlyFans 请先登录并打开已授权的作者主页")
		}
	}
	if ref := muyingPageRef(originStart); ref.kind != "" {
		current := muyingPageRef(page)
		if ref.kind != current.kind || ref.id != current.id {
			return result, false, errors.New("母婴天下页面已跳转")
		}
	}
	if kind, id := ymatouRoute(originStart); kind != "" {
		currentKind, currentID := ymatouRoute(page)
		if kind != currentKind || id != currentID || !strings.EqualFold(originStart.Hostname(), page.Hostname()) {
			return result, false, errors.New("洋码头商品页面已跳转")
		}
	}
	if ref := neteaseBlogRef(originStart); ref.id != "" && ref != neteaseBlogRef(page) {
		return result, false, errors.New("网易博客文章页面已跳转")
	}
	if kind, id := soukuanRoute(originStart); kind != "" {
		currentKind, currentID := soukuanRoute(page)
		if kind != currentKind || id != currentID || !strings.EqualFold(originStart.Hostname(), page.Hostname()) {
			return result, false, errors.New("搜款网商品页面已跳转")
		}
	}
	if start := mokoPageRef(originStart); start.kind != "" {
		current := mokoPageRef(page)
		if (start.kind == "post" && (current.kind != "post" || start.id != current.id)) ||
			(start.kind != "post" && (current.owner != start.owner || (start.kind == "category" && (current.kind != "category" || start.category != current.category)))) {
			return result, false, errors.New("美空页面已跳转到其他作品或作者")
		}
	}
	if id := xiaomiYoupinID(originStart); id != "" && id != xiaomiYoupinID(page) {
		return result, false, errors.New("小米有品商品页面已跳转")
	}
	if id := zcygovID(originStart); id != "" && (id != zcygovID(page) || !strings.EqualFold(originStart.Hostname(), page.Hostname())) {
		return result, false, errors.New("政采云商品页面已跳转")
	}
	if id := dribbbleShotID(originStart); id != "" && id != dribbbleShotID(page) {
		return result, false, errors.New("Dribbble 作品页面已跳转")
	}
	if kind, id := facebookRoute(originStart); kind != "" {
		currentKind, currentID := facebookRoute(page)
		if kind != currentKind || id != currentID {
			return result, false, errors.New("Facebook 图片页面已跳转，请完成登录后重试")
		}
	}
	if start := tiktokPageRef(originStart); start.kind != "" {
		current := tiktokPageRef(page)
		if current.kind == "" || !strings.EqualFold(start.author, current.author) || start.id != current.id {
			return result, false, errors.New("TikTok 页面已跳转到其他作者或作品")
		}
	}
	if id := mujiProductID(originStart); id != "" && id != mujiProductID(page) {
		return result, false, errors.New("无印良品商品页面已跳转")
	}
	if start := ehentaiRoute(originStart); start.kind != "" && (start != ehentaiRoute(page) || !ehentaiSafeQuery(originStart) || !ehentaiSafeQuery(page)) {
		return result, false, errors.New("E-Hentai 页面已跳转到其他画廊或图片")
	}
	if key := gallery121Key(originStart); key != "" && key != gallery121Key(page) {
		return result, false, errors.New("图片集页面已跳转到其他作品")
	}
	if isTwitterStatus(originStart) && !twitterSameStatus(originStart, page) {
		return result, false, errors.New("X 帖子已跳转到其他作者或作品")
	}
	if key := gallery128Key(originStart); key != "" && key != gallery128Key(page) {
		return result, false, errors.New("图片集页面已跳转到其他作品")
	}
	if isSizuoArticle(originStart) && !sizuoSameArticle(originStart, page) {
		return result, false, errors.New("四座网页面已跳转到其他作品")
	}
	if isWellcoPage(originStart) && !wellcoSameFetchPage(originStart, page) {
		return result, false, errors.New("Wellco 页面已跳转到其他商品或分类")
	}
	if is500pxChinaLegacyPage(page) {
		return result, false, errors.New("请等待 500px 中国站完成页面跳转和加载后重试")
	}
	if _, profile := xiaohongshuProfileID(originStart); profile && strings.EqualFold(page.Hostname(), "www.xiaohongshu.com") && page.Path == "/login" {
		return result, false, errors.New("小红书主页需要登录，请在下载浏览器中完成登录后重试")
	}
	if qzoneIsGroupAlbum(originStart) && !qzoneIsGroupAlbum(page) {
		return result, false, errors.New("请在下载浏览器中登录并打开 QQ 群相册后重试")
	}
	if _, groupList := qzoneGroupAlbumListID(originStart); groupList {
		if _, current := qzoneGroupAlbumListID(page); !current && !qzoneIsGroupAlbum(page) {
			return result, false, errors.New("请在下载浏览器中登录并打开 QQ 群相册后重试")
		}
	}
	if _, personal := qzonePersonalOwner(originStart); personal || qzonePersonalAlbumDetail(originStart) {
		if _, current := qzonePersonalOwner(page); !current && !qzonePersonalAlbumDetail(page) {
			return result, false, errors.New("请在下载浏览器中登录并打开 QQ 空间相册后重试")
		}
	}
	return result, false, nil
}

type renderedDocRoute struct {
	match   func(*url.URL) bool
	collect func(context.Context, *RenderedSession, *url.URL, *url.URL, *html.Node, renderedSnapshot) (Discovery, error)
}

func renderedDocCollect(fn func(context.Context, *html.Node, *url.URL) (Discovery, error)) func(context.Context, *RenderedSession, *url.URL, *url.URL, *html.Node, renderedSnapshot) (Discovery, error) {
	return func(ctx context.Context, _ *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return fn(ctx, doc, page)
	}
}

func renderedGetterDocCollect(fn func(context.Context, Getter, *html.Node, *url.URL) (Discovery, error)) func(context.Context, *RenderedSession, *url.URL, *url.URL, *html.Node, renderedSnapshot) (Discovery, error) {
	return func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return fn(ctx, s.Getter(), doc, page)
	}
}

func renderedPageDocCollect(fn func(context.Context, Getter, *url.URL, *html.Node) (Discovery, error)) func(context.Context, *RenderedSession, *url.URL, *url.URL, *html.Node, renderedSnapshot) (Discovery, error) {
	return func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return fn(ctx, s.Getter(), page, doc)
	}
}

func renderedSimpleDocCollect(fn func(context.Context, *url.URL, *html.Node) (Discovery, error)) func(context.Context, *RenderedSession, *url.URL, *url.URL, *html.Node, renderedSnapshot) (Discovery, error) {
	return func(ctx context.Context, _ *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return fn(ctx, page, doc)
	}
}

var renderedDocRoutes = []renderedDocRoute{
	{isDouyinProduct, renderedDocCollect(douyinProductPage)},
	{isYouzanProduct, renderedGetterDocCollect(youzanCollect)},
	{isIMDbPage, renderedPageDocCollect(imdbCollect)},
	{isSinaBlogArticle, renderedDocCollect(sinaBlogArticlePage)},
	{isDHgateProduct, renderedDocCollect(dhgateProductPage)},
	{isWeidianProduct, renderedGetterDocCollect(weidianCollect)},
	{isYupooPage, renderedPageDocCollect(yupooCollect)},
	{isZOLPage, renderedPageDocCollect(zolCollect)},
	{isAutohomePhoto, renderedPageDocCollect(autohomeCollect)},
	{isMadeInChinaProduct, renderedDocCollect(madeInChinaProductPage)},
	{isDangdangProduct, renderedPageDocCollect(dangdangCollect)},
	{isVIPProduct, renderedPageDocCollect(vipCollect)},
	{isSogouImageSearch, renderedPageDocCollect(sogouCollect)},
	{isOzonProduct, renderedDocCollect(ozonProductPage)},
	{isSOImageSearch, renderedPageDocCollect(soImagesCollect)},
	{isZhihuPage, renderedDocCollect(zhihuPage)},
	{isUnsplashPage, func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, snapshot renderedSnapshot) (Discovery, error) {
		if search, matched, err := s.captureUnsplashSearch(ctx, page, snapshot.URL, doc); matched {
			return search, err
		}
		return unsplashCollect(ctx, s.Getter(), page, doc)
	}},
	{isYanxuanProduct, renderedDocCollect(yanxuanProductPage)},
	{isJJsHouseProduct, renderedDocCollect(jjshouseProductPage)},
	{isBaijiahaoPage, renderedPageDocCollect(baijiahaoCollect)},
	{isToutiaoArticle, renderedDocCollect(toutiaoArticlePage)},
	{isAicaigouProduct, renderedDocCollect(aicaigouProductPage)},
	{isRajceAlbum, renderedPageDocCollect(rajceCollect)},
	{isSpoonflowerPage, renderedPageDocCollect(spoonflowerCollect)},
	{isMogujieProduct, renderedDocCollect(mogujieProductPage)},
	{isCNUWork, renderedDocCollect(cnuWorkPage)},
	{isYandePage, renderedPageDocCollect(yandeCollect)},
	{isSuningProduct, renderedPageDocCollect(suningCollect)},
	{isYiwugouProduct, renderedPageDocCollect(yiwugouCollect)},
	{isCtripAlbum, renderedPageDocCollect(ctripCollect)},
	{isGoooodPage, renderedPageDocCollect(goooodCollect)},
	{isFangAlbum, renderedDocCollect(fangAlbumPage)},
	{isArchDailyPage, renderedPageDocCollect(archDailyCollect)},
	{isWSYProduct, renderedDocCollect(wsyProductPage)},
	{isPexelsPhoto, renderedDocCollect(pexelsPhotoPage)},
	{isTemuProduct, renderedDocCollect(temuProductPage)},
	{isSheinProduct, func(ctx context.Context, _ *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return sheinCollect(ctx, page, doc)
	}},
	{isGelbooruPage, renderedPageDocCollect(gelbooruCollect)},
	{isXianyuItem, renderedDocCollect(xianyuItemPage)},
	{isDewuProduct, renderedDocCollect(dewuProductPage)},
	{isWikiArtAuthor, renderedPageDocCollect(wikiArtCollect)},
	{isKuaishouPost, renderedGetterDocCollect(kuaishouCollect)},
	{isDouyinContent, renderedDocCollect(douyinContentPage)},
	{isIssuuDocument, func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return issuuRenderedCollect(ctx, s, page, doc)
	}},
	{isHouzzProject, renderedDocCollect(houzzProjectPage)},
	{isMihuashiPage, func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, snapshot renderedSnapshot) (Discovery, error) {
		return s.captureMihuashi(ctx, doc, page, snapshot.URL)
	}},
	{isLightInTheBoxProduct, renderedDocCollect(lightInTheBoxProductPage)},
	{isOnexPhoto, renderedDocCollect(onexPhotoPage)},
	{isOnexGallery, renderedDocCollect(onexGalleryPage)},
	{isPhotography35Photo, renderedDocCollect(photography35PhotoPage)},
	{isPhotography35Author, renderedPageDocCollect(photography35AuthorCollect)},
	{isPconlinePhoto, renderedPageDocCollect(pconlineCollect)},
	{isImgsrcPage, renderedDocCollect(imgsrcRenderedPage)},
	{isMtimePage, func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, _ *html.Node, _ renderedSnapshot) (Discovery, error) {
		return discoverMtime(ctx, s.Getter(), page)
	}},
	{isAnimePicturesPage, renderedPageDocCollect(animePicturesCollect)},
	{isFuraffinityPage, renderedPageDocCollect(furaffinityCollect)},
	{isGomeProduct, renderedPageDocCollect(gomeCollect)},
	{isDianpingPage, renderedPageDocCollect(dianpingCollect)},
	{isNipicPage, renderedPageDocCollect(nipicCollect)},
	{isQyerAlbum, renderedSimpleDocCollect(qyerAlbum)},
	{isMuyingPage, renderedPageDocCollect(muyingCollect)},
	{isNeteaseBlogArticle, renderedSimpleDocCollect(neteaseBlogArticle)},
	{isMokoPage, renderedPageDocCollect(mokoCollect)},
	{isDribbbleShot, renderedSimpleDocCollect(dribbbleShot)},
	{isTikTokPage, func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, snapshot renderedSnapshot) (Discovery, error) {
		return s.captureTikTok(ctx, doc, page, snapshot.URL)
	}},
	{isMujiProduct, renderedPageDocCollect(mujiCollect)},
	{isEhentaiPage, renderedPageDocCollect(ehentaiCollect)},
	{isGallery121, renderedPageDocCollect(gallery121Collect)},
	{isTwitterStatus, func(ctx context.Context, _ *RenderedSession, originStart *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return twitterCollect(ctx, twitterCapturePage(originStart, page), doc)
	}},
	{isTwitterProfile, func(ctx context.Context, s *RenderedSession, originStart *url.URL, page *url.URL, _ *html.Node, _ renderedSnapshot) (Discovery, error) {
		return twitterProfileCapture(ctx, s, originStart, page)
	}},
	{isGallery128Page, renderedPageDocCollect(gallery128Collect)},
	{isSizuoArticle, renderedPageDocCollect(sizuoCollect)},
	{isWellcoPage, renderedPageDocCollect(wellcoCollect)},
	{isBingImageDetail, renderedPageDocCollect(bingDetailCollect)},
	{is1688Offer, renderedPageDocCollect(offer1688Collect)},
	{isBilibiliPost, renderedDocCollect(bilibiliPostPage)},
	{isImgurPage, renderedDocCollect(imgurPage)},
	{isFlickrPage, func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		return flickrCollect(ctx, s.Getter(), page, doc, true)
	}},
	{isHuabanPage, renderedPageDocCollect(huabanCollect)},
	{isWechatArticle, renderedDocCollect(wechatArticlePage)},
	{isJDProduct, renderedPageDocCollect(jdCollect)},
	{isAliExpressProduct, renderedPageDocCollect(aliExpressCollect)},
	{isAmazonSearch, renderedPageDocCollect(amazonSearchCollect)},
	{isAmazonProduct, renderedPageDocCollect(amazonCollect)},
	{isInstagramPost, renderedDocCollect(instagramPostPage)},
	{isPinduoduoProduct, renderedPageDocCollect(pinduoduoCollect)},
	{isTuchongPage, func(ctx context.Context, s *RenderedSession, _ *url.URL, page *url.URL, doc *html.Node, _ renderedSnapshot) (Discovery, error) {
		if tuchongRouteOf(page).post == "" {
			if tuchongVerificationPage(doc) {
				return Discovery{IsPage: true}, errTuchongVerification
			}
			return discoverTuchong(ctx, s.Getter(), page)
		}
		return tuchongPostPage(ctx, doc, page)
	}},
	{func(u *url.URL) bool { return isBehanceProject(u) || isBehanceProfile(u) }, renderedPageDocCollect(behanceCollect)},
	{isZcoolWork, renderedDocCollect(zcoolWorkPage)},
	{is500pxPage, renderedDocCollect(collect500px)},
	{isAlibabaProduct, renderedPageDocCollect(alibabaCollect)},
	{isDuitangPage, renderedPageDocCollect(duitangCollect)},
	{isPinterestPage, renderedPageDocCollect(collectPinterest)},
	{isEbaySearch, renderedPageDocCollect(ebaySearchCollect)},
	{isEbayProduct, renderedPageDocCollect(ebayCollect)},
	{isDeviantArtWork, renderedDocCollect(deviantArtWorkPage)},
	{isShopeeProduct, renderedPageDocCollect(shopeeCollect)},
	{isEtsyProduct, renderedDocCollect(etsyProductPage)},
	{isTumblrPost, renderedDocCollect(tumblrPostPage)},
	{isYahooJPProduct, renderedDocCollect(yahooJPProductPage)},
	{isLazadaProduct, renderedDocCollect(lazadaProductPage)},
	{isTaobaoItem, renderedPageDocCollect(taobaoCollect)},
}

func (s *RenderedSession) captureMatchedSite(ctx context.Context, originStart, page *url.URL, snapshot renderedSnapshot) (Discovery, bool, error) {
	if isGoogleImageSearch(originStart) {
		d, err := googleImagesCapture(ctx, s, originStart, page)
		return d, true, err
	}
	if (isTemuSearch(originStart) || isTemuHome(originStart)) && isTemuSearch(page) {
		d, err := temuSearchCapture(ctx, s, originStart, page)
		return d, true, err
	}
	if albums, matched, err := s.captureQzoneGroupList(ctx, page, snapshot.URL); matched {
		return albums, true, err
	}
	if album, matched, err := s.captureQzoneGroupAlbum(ctx, page, snapshot.URL); matched {
		return album, true, err
	}
	if albums, matched, err := s.captureQzonePersonal(ctx, page, snapshot.URL); matched {
		return albums, true, err
	}
	if profile, matched, err := s.captureXiaohongshuProfile(ctx, page, snapshot.URL); matched {
		return profile, true, err
	}
	if note, matched, err := s.captureXiaohongshuNote(ctx, page, snapshot.URL); matched {
		return note, true, err
	}
	if photos, matched, err := s.capturePhotoplus(ctx, page, snapshot.URL); matched {
		return photos, true, err
	}
	if photos, matched, err := s.capturePailixiang(ctx, page, snapshot.URL); matched {
		return photos, true, err
	}
	if photos, matched, err := s.captureOnlyFans(ctx, page, snapshot.URL); matched {
		return photos, true, err
	}
	if isYmatouProduct(page) {
		d, err := ymatouCapture(ctx, s, page)
		return d, true, err
	}
	if isSoukuanProduct(page) {
		d, err := soukuanCapture(ctx, s, page)
		return d, true, err
	}
	if isXiaomiYoupinProduct(page) {
		d, err := s.captureXiaomiYoupin(ctx, page, snapshot.URL)
		return d, true, err
	}
	if isZcygovProduct(page) {
		d, err := zcygovCapture(ctx, s, page)
		return d, true, err
	}
	if isFacebookPage(page) {
		d, err := facebookCapture(ctx, s, page)
		return d, true, err
	}
	if isBilibiliSpace(page) {
		d, err := discoverBilibiliSpace(ctx, s.Getter(), page)
		return d, true, err
	}
	if isPixivArtwork(page) {
		d, err := discoverPixivArtwork(ctx, s.Getter(), page)
		return d, true, err
	}
	if isPixivUser(page) {
		d, err := discoverPixivUser(ctx, s.Getter(), page)
		return d, true, err
	}
	if isWeiboContent(page) {
		d, err := discoverWeiboContent(ctx, s.Getter(), page)
		return d, true, err
	}
	if isDoubanPage(page) {
		d, err := discoverDouban(ctx, s.Getter(), page)
		return d, true, err
	}
	if isArtstationPage(page) {
		d, err := discoverArtstation(ctx, s.Getter(), page)
		return d, true, err
	}
	if isWeishangPage(page) {
		d, err := discoverWeishang(ctx, s.Getter(), page)
		return d, true, err
	}
	if isSinaBlogList(page) {
		d, err := discoverSinaBlogList(ctx, s.Getter(), page)
		return d, true, err
	}
	if isAicaigouShop(page) {
		d, err := discoverAicaigouShop(ctx, s.Getter(), page)
		return d, true, err
	}
	for _, route := range renderedDocRoutes {
		if !route.match(page) {
			continue
		}
		if snapshot.TooLarge || len(snapshot.HTML) == 0 || len(snapshot.HTML[0]) > maxPageBytes {
			return Discovery{IsPage: true}, true, errors.New("渲染网页超过 8 MiB 的扫描上限")
		}
		doc, err := html.Parse(strings.NewReader(snapshot.HTML[0]))
		if err != nil {
			return Discovery{IsPage: true}, true, err
		}
		d, err := route.collect(ctx, s, originStart, page, doc, snapshot)
		return d, true, err
	}
	return Discovery{}, false, nil
}

// Capture reads the currently visible page after the user has completed login.
func (s *RenderedSession) Capture(ctx context.Context) (Discovery, error) {
	result := Discovery{IsPage: true}
	s.mu.Lock()
	s.pageURL = nil
	s.pageIP = netip.Addr{}
	originStart := s.start
	expected := s.expected
	s.mu.Unlock()
	var expectedURL *url.URL
	if expected != "" {
		expectedURL, _ = crawlInputURL(expected)
	}
	if err := Wait(ctx, 400*time.Millisecond); err != nil {
		return result, err
	}
	seen := map[string]bool{}
	var first *url.URL
	var firstRaw string
	var originalY float64
	var partial error
	defer func() {
		if tab := s.activeTab(); first != nil && tab != nil && tab.Err() == nil {
			restore, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = runRendered(restore, tab, fingerprint.Evaluate(fmt.Sprintf(`if (location.href === %q) window.scrollTo(0, %g)`, firstRaw, originalY), nil))
		}
	}()
	for step := 0; step <= maxRenderedScrolls; step++ {
		snapshot, err := s.captureSnapshot(ctx, originStart, step == 0 && renderedAccessSite(originStart) != "")
		if err != nil {
			return result, err
		}
		if expected != "" && !renderedURLMatches(expected, snapshot.URL, expectedURL, false) {
			return result, errors.New("浏览器页面已变化，请返回目标页面后重新下载")
		}
		page, err := crawlInputURL(snapshot.URL)
		if err != nil || !sameRenderedSite(originStart, page) {
			return result, errors.New("浏览器当前页面已离开原始站点，请返回目标网页后重试")
		}
		if validated, done, err := s.validateRenderedPage(ctx, originStart, page, snapshot.Status); done || err != nil {
			return validated, err
		}
		if first == nil {
			first, firstRaw, originalY = page, snapshot.URL, snapshot.ScrollY
			result.Title = strings.TrimSpace(snapshot.Title)
			s.mu.Lock()
			s.pageURL = page
			if s.docURL != nil && s.docIP.IsValid() && sameOrigin(s.docURL, page) {
				s.pageIP = s.docIP
			} else if literal, err := netip.ParseAddr(page.Hostname()); err == nil {
				s.pageIP = literal.Unmap()
			}
			s.mu.Unlock()
			if captured, matched, err := s.captureMatchedSite(ctx, originStart, page, snapshot); matched {
				return captured, err
			}
		} else if page.String() != first.String() {
			return result, errors.New("采集期间网页地址发生变化，已保留发现的图片")
		}
		if snapshot.TooLarge {
			return result, errors.New("渲染网页超过 8 MiB 的扫描上限")
		}
		if err := addRenderedSnapshot(&result, seen, page, snapshot); err != nil {
			return result, err
		}
		if snapshot.Truncated {
			partial = errors.Join(partial, errors.New("渲染网页超过 10000 个元素的扫描上限"))
		}
		if snapshot.ScrollY+snapshot.Viewport >= snapshot.Height-2 || snapshot.Viewport <= 0 {
			break
		}
		if step == maxRenderedScrolls {
			if !isPinterestSearch(page) {
				partial = errors.Join(partial, errors.New("网页滚动超过 8 屏的扫描上限"))
			}
			break
		}
		if err := s.run(ctx, fingerprint.Evaluate(`window.scrollBy({top: window.innerHeight, behavior: "instant"})`, nil)); err != nil {
			return result, err
		}
		if err := Wait(ctx, 300*time.Millisecond); err != nil {
			return result, err
		}
	}
	if first == nil {
		return result, errors.New("没有可采集的网页")
	}
	if isPinterestSearch(first) && len(result.Items) == 0 {
		return result, errors.Join(partial, errors.New("Pinterest 搜索页未发现可下载的 Pin 图片，请等待结果加载后重试"))
	}
	return result, partial
}

func addRenderedSnapshot(result *Discovery, seen map[string]bool, page *url.URL, snapshot renderedSnapshot) error {
	pinterestSearch := isPinterestSearch(page)
	base := page
	if u, err := crawlURL(page, snapshot.Base); err == nil {
		base = u
	}
	add := func(raw string) {
		u, err := crawlURL(base, raw)
		if err != nil || u.User != nil {
			return
		}
		if pinterestSearch {
			item, ok := pinterestItem(page, u.String())
			if ok && !seen[item.URL] {
				seen[item.URL] = true
				result.Items = append(result.Items, item)
			}
			return
		}
		normalized := weiboOriginalURL(page.String(), u.String())
		normalized, alternatives := twitterOriginalURLs(page.String(), normalized)
		if seen[normalized] {
			return
		}
		seen[normalized] = true
		item := Item{URL: normalized, AlternateURLs: alternatives}
		if ref := imageReferer(page.String(), item.URL); ref != "" {
			item.Headers = map[string]string{"Referer": ref}
		}
		result.Items = append(result.Items, item)
	}
	total := 0
	for _, markup := range snapshot.HTML {
		total += len(markup)
		if total > maxPageBytes {
			return errors.New("渲染网页超过 8 MiB 的扫描上限")
		}
		doc, err := html.Parse(strings.NewReader(markup))
		if err != nil {
			return err
		}
		walkHTML(doc, func(n *html.Node) {
			if n.Type != html.ElementNode || (pinterestSearch && !pinterestSearchPinImage(page, n)) {
				return
			}
			for _, raw := range imageCandidates(n) {
				add(raw)
			}
			if n.Data == "a" {
				if u, err := crawlURL(base, attribute(n, "href")); err == nil && imagePath(u.Path) {
					add(u.String())
				}
			}
		})
	}
	if pinterestSearch {
		return nil
	}
	for _, raw := range snapshot.Current {
		add(raw)
	}
	for _, value := range snapshot.Background {
		for _, match := range cssURL.FindAllStringSubmatch(value, -1) {
			add(strings.Trim(strings.TrimSpace(match[1]), `"'`))
		}
	}
	return nil
}
