package download

import (
	"context"
	"errors"
	"net/url"
)

// siteRoute maps a matched root URL to its site-specific discovery handler.
// Routes are evaluated in declaration order; more specific URL shapes must appear
// before broader patterns on the same host (e.g. Bing detail before Bing search,
// 1688 albums before 1688 offer, X status/media before X profile).
type siteRoute struct {
	name            string
	match           func(*url.URL) bool
	discover        func(context.Context, Getter, *url.URL) (Discovery, error)
	fallbackWebsite bool
}

func unsupportedPageRoute(name string, match func(*url.URL) bool, errFn func() error) siteRoute {
	return siteRoute{
		name:  name,
		match: match,
		discover: func(context.Context, Getter, *url.URL) (Discovery, error) {
			return Discovery{IsPage: true}, errFn()
		},
	}
}

func staticError(msg string) func() error {
	return func() error { return errors.New(msg) }
}

var siteRoutes = []siteRoute{
	// Qzone pre-checks must run before general site extractors.
	unsupportedPageRoute("qzone_personal_owner", func(u *url.URL) bool {
		_, personal := qzonePersonalOwner(u)
		return personal
	}, staticError("QQ 空间相册请使用下载浏览器登录后采集")),
	unsupportedPageRoute("qzone_personal_album_detail", qzonePersonalAlbumDetail,
		staticError("QQ 空间单相册详情暂不支持，请打开相册列表后重试")),
	unsupportedPageRoute("qzone_group_album_list", func(u *url.URL) bool {
		_, groupList := qzoneGroupAlbumListID(u)
		return groupList
	}, staticError("QQ 群相册请使用下载浏览器登录后采集")),

	{name: "baidu_image_search", match: isBaiduImageSearch, discover: discoverBaiduImages, fallbackWebsite: true},
	{name: "bing_image_detail", match: isBingImageDetail, discover: discoverBingDetail},
	{name: "bing_image_search", match: isBingImageSearch, discover: discoverBingImages, fallbackWebsite: true},
	{name: "tieba_thread", match: isTiebaThread, discover: discoverTiebaThread},
	{name: "1688_album_list", match: is1688AlbumList, discover: discover1688Albums, fallbackWebsite: true},
	{
		name:            "1688_album_detail",
		match:           func(u *url.URL) bool { return album1688DetailID(u) != "" },
		discover:        discover1688Album,
		fallbackWebsite: true,
	},
	{name: "1688_offer", match: is1688Offer, discover: discover1688Offer},
	{name: "bilibili_post", match: isBilibiliPost, discover: discoverBilibiliPost},
	{name: "bilibili_space", match: isBilibiliSpace, discover: discoverBilibiliSpace},
	{name: "imgur_page", match: isImgurPage, discover: discoverImgurPage},
	{name: "taobao_item", match: isTaobaoItem, discover: discoverTaobaoItem},
	{name: "pixiv_artwork", match: isPixivArtwork, discover: discoverPixivArtwork},
	{name: "pixiv_user", match: isPixivUser, discover: discoverPixivUser},
	{name: "flickr_page", match: isFlickrPage, discover: discoverFlickr},
	{name: "weibo_content", match: isWeiboContent, discover: discoverWeiboContent},
	{name: "douban_page", match: isDoubanPage, discover: discoverDouban},
	{name: "huaban_page", match: isHuabanPage, discover: discoverHuaban},
	{name: "wechat_article", match: isWechatArticle, discover: discoverWechatArticle},
	{name: "artstation_page", match: isArtstationPage, discover: discoverArtstation},
	{name: "jd_product", match: isJDProduct, discover: discoverJDProduct},
	{name: "aliexpress_product", match: isAliExpressProduct, discover: discoverAliExpressProduct},
	{name: "amazon_search", match: isAmazonSearch, discover: discoverAmazonSearch},
	{name: "amazon_product", match: isAmazonProduct, discover: discoverAmazonProduct},
	{name: "instagram_post", match: isInstagramPost, discover: discoverInstagramPost},
	{name: "pinduoduo_product", match: isPinduoduoProduct, discover: discoverPinduoduoProduct},
	{name: "tuchong_page", match: isTuchongPage, discover: discoverTuchong},
	{
		name:     "behance",
		match:    func(u *url.URL) bool { return isBehanceProject(u) || isBehanceProfile(u) },
		discover: discoverBehance,
	},
	{name: "zcool_work", match: isZcoolWork, discover: discoverZcoolWork},
	{name: "500px_china", match: is500pxChinaPage, discover: discover500pxChina},
	{name: "500px", match: is500pxPage, discover: discover500px},
	{name: "alibaba_product", match: isAlibabaProduct, discover: discoverAlibabaProduct},
	{name: "duitang_page", match: isDuitangPage, discover: discoverDuitang},
	{name: "weishang_page", match: isWeishangPage, discover: discoverWeishang},
	{name: "pinterest_page", match: isPinterestPage, discover: discoverPinterest},
	{name: "ebay_search", match: isEbaySearch, discover: discoverEbaySearch},
	{name: "ebay_product", match: isEbayProduct, discover: discoverEbayProduct},
	{name: "deviantart_work", match: isDeviantArtWork, discover: discoverDeviantArtWork},
	{name: "shopee_product", match: isShopeeProduct, discover: discoverShopeeProduct},
	{name: "etsy_product", match: isEtsyProduct, discover: discoverEtsyProduct},
	{name: "tumblr_post", match: isTumblrPost, discover: discoverTumblrPost},
	{name: "yahoo_jp_product", match: isYahooJPProduct, discover: discoverYahooJPProduct},
	{name: "lazada_product", match: isLazadaProduct, discover: discoverLazadaProduct},
	{name: "douyin_product", match: isDouyinProduct, discover: discoverDouyinProduct},
	{name: "youzan_product", match: isYouzanProduct, discover: discoverYouzanProduct},
	{name: "imdb_page", match: isIMDbPage, discover: discoverIMDb},
	{name: "sina_blog_article", match: isSinaBlogArticle, discover: discoverSinaBlogArticle},
	{name: "sina_blog_list", match: isSinaBlogList, discover: discoverSinaBlogList},
	{name: "dhgate_product", match: isDHgateProduct, discover: discoverDHgateProduct},
	{name: "weidian_product", match: isWeidianProduct, discover: discoverWeidianProduct},
	{name: "yupoo_page", match: isYupooPage, discover: discoverYupoo},
	{name: "zol_page", match: isZOLPage, discover: discoverZOL},
	{name: "autohome_photo", match: isAutohomePhoto, discover: discoverAutohomePhoto},
	{name: "made_in_china_product", match: isMadeInChinaProduct, discover: discoverMadeInChinaProduct},
	{name: "dangdang_product", match: isDangdangProduct, discover: discoverDangdangProduct},
	{name: "vip_product", match: isVIPProduct, discover: discoverVIPProduct},
	{name: "sogou_image_search", match: isSogouImageSearch, discover: discoverSogouImages},
	{name: "ozon_product", match: isOzonProduct, discover: discoverOzonProduct},
	{name: "so_image_search", match: isSOImageSearch, discover: discoverSOImages},
	{name: "zhihu_page", match: isZhihuPage, discover: discoverZhihu},
	{name: "unsplash_page", match: isUnsplashPage, discover: discoverUnsplash},
	{name: "yanxuan_product", match: isYanxuanProduct, discover: discoverYanxuanProduct},
	{name: "jjshouse_product", match: isJJsHouseProduct, discover: discoverJJsHouse},
	{name: "baijiahao_page", match: isBaijiahaoPage, discover: discoverBaijiahao},
	{name: "toutiao_article", match: isToutiaoArticle, discover: discoverToutiaoArticle},
	{name: "aicaigou_product", match: isAicaigouProduct, discover: discoverAicaigouProduct},
	{name: "aicaigou_shop", match: isAicaigouShop, discover: discoverAicaigouShop},
	{name: "rajce_album", match: isRajceAlbum, discover: discoverRajceAlbum},
	unsupportedPageRoute("rajce_profile", isRajceProfile, rajceProfileUnsupported),
	{name: "spoonflower_page", match: isSpoonflowerPage, discover: discoverSpoonflower},
	{name: "mogujie_product", match: isMogujieProduct, discover: discoverMogujieProduct},
	{name: "cnu_work", match: isCNUWork, discover: discoverCNUWork},
	unsupportedPageRoute("cnu_user", isCNUUser, cnuUserUnsupported),
	{name: "yande_page", match: isYandePage, discover: discoverYande},
	{name: "suning_product", match: isSuningProduct, discover: discoverSuningProduct},
	{name: "yiwugou_product", match: isYiwugouProduct, discover: discoverYiwugouProduct},
	{name: "ctrip_album", match: isCtripAlbum, discover: discoverCtripAlbum},
	{name: "gooood_page", match: isGoooodPage, discover: discoverGooood},
	{name: "fang_album", match: isFangAlbum, discover: discoverFangAlbum},
	{name: "archdaily_page", match: isArchDailyPage, discover: discoverArchDaily},
	{name: "photoplus_page", match: isPhotoplusPage, discover: discoverPhotoplus},
	{name: "wsy_product", match: isWSYProduct, discover: discoverWSYProduct},
	{name: "pexels_photo", match: isPexelsPhoto, discover: discoverPexels},
	{name: "temu_search", match: isTemuSearch, discover: discoverTemuSearch},
	{name: "temu_product", match: isTemuProduct, discover: discoverTemuProduct},
	{name: "shein_product", match: isSheinProduct, discover: discoverShein},
	{name: "gelbooru_page", match: isGelbooruPage, discover: discoverGelbooru},
	{name: "xianyu_item", match: isXianyuItem, discover: discoverXianyu},
	{name: "dewu_product", match: isDewuProduct, discover: discoverDewuProduct},
	{name: "pailixiang_page", match: isPailixiangPage, discover: discoverPailixiang},
	{name: "wikiart_author", match: isWikiArtAuthor, discover: discoverWikiArt},
	{name: "kuaishou_post", match: isKuaishouPost, discover: discoverKuaishouPost},
	unsupportedPageRoute("alltuu_album", isAlltuuAlbum, alltuuUnsupported),
	{name: "douyin_content", match: isDouyinContent, discover: discoverDouyinContent},
	{name: "issuu_document", match: isIssuuDocument, discover: discoverIssuu},
	{name: "houzz_project", match: isHouzzProject, discover: discoverHouzzProject},
	{name: "mihuashi_page", match: isMihuashiPage, discover: discoverMihuashi},
	{name: "lightinthebox_product", match: isLightInTheBoxProduct, discover: discoverLightInTheBoxProduct},
	{
		name:     "onex",
		match:    func(u *url.URL) bool { return isOnexPhoto(u) || isOnexGallery(u) },
		discover: discoverOnex,
	},
	{name: "photography35_photo", match: isPhotography35Photo, discover: discoverPhotography35Photo},
	{name: "photography35_author", match: isPhotography35Author, discover: discoverPhotography35Author},
	{name: "pconline_photo", match: isPconlinePhoto, discover: discoverPconlinePhoto},
	{name: "imgsrc_page", match: isImgsrcPage, discover: discoverImgsrc},
	{name: "mtime_page", match: isMtimePage, discover: discoverMtime},
	{name: "anime_pictures_page", match: isAnimePicturesPage, discover: discoverAnimePictures},
	{name: "furaffinity_page", match: isFuraffinityPage, discover: discoverFuraffinity},
	{name: "gome_product", match: isGomeProduct, discover: discoverGome},
	{name: "dianping_page", match: isDianpingPage, discover: discoverDianping},
	{name: "nipic_page", match: isNipicPage, discover: discoverNipic},
	{name: "qyer_album", match: isQyerAlbum, discover: discoverQyerAlbum},
	{name: "onlyfans_site", match: isOnlyFansSite, discover: discoverOnlyFans},
	{name: "muying_page", match: isMuyingPage, discover: discoverMuying},
	{name: "ymatou_product", match: isYmatouProduct, discover: discoverYmatou},
	{name: "netease_blog_article", match: isNeteaseBlogArticle, discover: discoverNeteaseBlog},
	{name: "soukuan_product", match: isSoukuanProduct, discover: discoverSoukuan},
	{name: "moko_page", match: isMokoPage, discover: discoverMoko},
	{name: "xiaomi_youpin_product", match: isXiaomiYoupinProduct, discover: discoverXiaomiYoupin},
	{name: "zcygov_product", match: isZcygovProduct, discover: discoverZcygov},
	{name: "netease_photo_page", match: isNeteasePhotoPage, discover: discoverNeteasePhoto},
	{name: "dribbble_shot", match: isDribbbleShot, discover: discoverDribbble},
	{name: "facebook_page", match: isFacebookPage, discover: discoverFacebook},
	{name: "tiktok_page", match: isTikTokPage, discover: discoverTikTok},
	{name: "muji_product", match: isMujiProduct, discover: discoverMuji},
	{name: "ehentai_page", match: isEhentaiPage, discover: discoverEhentai},
	{name: "gallery121", match: isGallery121, discover: discoverGallery121},
	{name: "twitter_status", match: isTwitterStatus, discover: discoverTwitterStatus},
	unsupportedPageRoute("twitter_profile_media", isTwitterProfileMedia,
		staticError("X 媒体页可能需要登录，当前尚未支持；请打开作者主页或单个帖子")),
	{name: "twitter_profile", match: isTwitterProfile, discover: discoverTwitterProfile},
	{name: "gallery128_page", match: isGallery128Page, discover: discoverGallery128},
	{name: "sizuo_article", match: isSizuoArticle, discover: discoverSizuo},
	{name: "wellco_page", match: isWellcoPage, discover: discoverWellco},
	{name: "google_image_search", match: isGoogleImageSearch, discover: discoverGoogleImages},
	unsupportedPageRoute("qzone_group_album", qzoneIsGroupAlbum,
		staticError("QQ 群相册请使用下载浏览器登录后采集")),
}
