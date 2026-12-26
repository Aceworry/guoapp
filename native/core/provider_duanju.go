package core

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	sourceMaoguo  = "maoguo"
	sourceFanguo  = "fanguo"
	sourceHeguo   = "heguo"
	sourceXingguo = "xingguo"

	duanjuMaxBodyBytes = 8 * 1024 * 1024
	duanjuUserAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	maoguoBaseURL  = "https://api-store.qmplaylet.com"
	maoguoReadURL  = "https://api-read.qmplaylet.com"
	fanguoBaseURL  = "https://xifan-api-cn.youlishipin.com"
	heguoBaseURL   = "https://www.kuaikaw.cn"
	xingguoBaseURL = "https://read.api.duodutek.com"
)

type duanjuSourceSpec struct {
	ID       string
	Name     string
	Base     string
	Kind     string
	Agent    string
	Referer  string
	Searcher bool
	Paged    bool
	Browser  bool
}

var duanjuProviderCatalog = []duanjuSourceSpec{
	{ID: sourceMaoguo, Name: "猫果", Base: maoguoBaseURL, Kind: "api", Searcher: true},
	{ID: sourceFanguo, Name: "饭果", Base: fanguoBaseURL, Kind: "api", Searcher: true},
	{ID: sourceHeguo, Name: "河果", Base: heguoBaseURL, Kind: "next", Searcher: true},
	{ID: sourceXingguo, Name: "星果", Base: xingguoBaseURL, Kind: "api", Searcher: true},
}

var duanjuMarkupPattern = regexp.MustCompile(`<[^>]{1,80}>`)

func duanjuPlainText(raw string) string {
	text := strings.TrimSpace(raw)
	if !strings.Contains(text, "<") {
		return text
	}
	text = duanjuMarkupPattern.ReplaceAllString(text, "")
	text = strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'").Replace(text)
	return strings.Join(strings.Fields(text), " ")
}

const (
	heguoSearchPath       = "/seo/video/6007"
	heguoSearchPName      = "www.kuaikaw.cn"
	heguoSearchSourceType = 1
)

var duanjuSourceAliases = map[string]string{
	"maoguo": "maoguo", "qimao": sourceMaoguo, "七猫": sourceMaoguo, "api-store.qmplaylet.com": sourceMaoguo,
	"fanguo": "fanguo", "xifan": sourceFanguo, "西饭": sourceFanguo, "xifan-api-cn.youlishipin.com": sourceFanguo,
	"heguo": "heguo", "hema": sourceHeguo, "河马": sourceHeguo, "www.kuaikaw.cn": sourceHeguo, "kuaikaw.cn": sourceHeguo,
	"xingguo": "xingguo", "xingxing": sourceXingguo, "星星": sourceXingguo, "read.api.duodutek.com": sourceXingguo,
}

var duanjuSourcesByName = func() map[string]duanjuSourceSpec {
	registry := map[string]duanjuSourceSpec{}
	for _, spec := range duanjuProviderCatalog {
		registry[spec.ID] = spec
	}
	return registry
}()

func isDuanjuProviderSource(source string) bool {
	_, found := duanjuSourcesByName[canonicalProviderSource(source)]
	return found
}

func duanjuSourceSpecFor(source string) (duanjuSourceSpec, bool) {
	spec, found := duanjuSourcesByName[canonicalProviderSource(source)]
	return spec, found
}

func duanjuSourceName(source string) string {
	if spec, found := duanjuSourceSpecFor(source); found {
		return spec.Name
	}
	return canonicalProviderSource(source)
}

func (d *Downloader) duanjuBaseURL(source string) string {
	spec, found := duanjuSourceSpecFor(source)
	if !found {
		return ""
	}
	if configured := d.providerHosts[canonicalProviderSource(source)]; configured != "" {
		return strings.TrimRight(configured, "/")
	}
	return strings.TrimRight(spec.Base, "/")
}

func duanjuSourceForHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	switch {
	case host == "api-store.qmplaylet.com" || host == "api-read.qmplaylet.com":
		return sourceMaoguo
	case host == "xifan-api-cn.youlishipin.com":
		return sourceFanguo
	case host == "www.kuaikaw.cn" || host == "kuaikaw.cn":
		return sourceHeguo
	case host == "read.api.duodutek.com":
		return sourceXingguo
	default:
		return ""
	}
}

func validDuanjuCategory(source, category string) bool {
	if category == "" {
		return true
	}
	if len(category) > 128 || strings.ContainsAny(category, "|/\\\x00\r\n") {
		return false
	}
	switch canonicalProviderSource(source) {
	case sourceHeguo, sourceXingguo, sourceMaoguo:
		return webProviderNumericID.MatchString(strings.SplitN(category, "-", 2)[0])
	case sourceFanguo:
		return true
	default:
		return true
	}
}

type duanjuCategory struct {
	ID   string
	Name string
}

var duanjuStaticCategories = map[string][]duanjuCategory{
	sourceMaoguo: {
		{ID: "0", Name: "推荐"},
	},
	sourceFanguo: {
		{ID: "都市", Name: "都市"},
		{ID: "甜宠", Name: "甜宠"},
		{ID: "逆袭", Name: "逆袭"},
		{ID: "战神", Name: "战神"},
		{ID: "古装", Name: "古装"},
		{ID: "穿越", Name: "穿越"},
		{ID: "萌宝", Name: "萌宝"},
	},
	sourceXingguo: {
		{ID: "1287", Name: "推荐一"},
		{ID: "1288", Name: "推荐二"},
		{ID: "1289", Name: "推荐三"},
		{ID: "1290", Name: "推荐四"},
		{ID: "1291", Name: "推荐五"},
	},
	sourceHeguo: {
		{ID: "462", Name: "甜宠"},
		{ID: "1102", Name: "古装仙侠"},
		{ID: "1145", Name: "现代言情"},
		{ID: "1170", Name: "青春"},
		{ID: "585", Name: "豪门恩怨"},
		{ID: "417-464", Name: "逆袭"},
		{ID: "439-465", Name: "重生"},
		{ID: "1159", Name: "系统"},
		{ID: "1147", Name: "总裁"},
		{ID: "943", Name: "职场商战"},
	},
}

func duanjuQueryEscape(value string) string { return url.QueryEscape(strings.TrimSpace(value)) }

func duanjuAbsolute(base, reference string) string {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return ""
	}
	if strings.HasPrefix(reference, "//") {
		return "https:" + reference
	}
	address, err := url.Parse(reference)
	if err != nil {
		return ""
	}
	if address.IsAbs() {
		return address.String()
	}
	origin, err := url.Parse(strings.TrimRight(base, "/") + "/")
	if err != nil {
		return ""
	}
	return origin.ResolveReference(address).String()
}

func sortDuanjuChapters(chapters []Chapter) {
	sort.SliceStable(chapters, func(i, j int) bool {
		left, _ := strconv.Atoi(chapters[i].EpisodeString(i + 1))
		right, _ := strconv.Atoi(chapters[j].EpisodeString(j + 1))
		return left < right
	})
}
