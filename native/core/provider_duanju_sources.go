package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func fanguoDramaFromNode(node map[string]any, base string) Drama {
	id := duanjuFindString(node, "duanjuId", "duanju_id", "id")
	if id == "" {
		return Drama{}
	}
	source := duanjuFindString(node, "source")
	sourceKey := id
	if source != "" {
		sourceKey = id + "#" + source
	}
	tags := duanjuStringList(node["categories"])
	return Drama{
		ID:           providerDramaID(sourceFanguo, sourceKey),
		Source:       sourceFanguo,
		SourceID:     sourceKey,
		Title:        duanjuFindString(node, "title", "name"),
		Intro:        duanjuFindString(node, "description", "desc", "intro"),
		Cover:        duanjuCover(base, node, "coverImageUrl", "cover_image_url", "cover"),
		EpisodeCount: json.Number(strconv.Itoa(duanjuFindInt(node, "total", "totalEpisodeNum"))),
		Category:     duanjuCSV(tags),
		Tags:         tags,
		ChannelName:  duanjuSourceName(sourceFanguo),
	}
}

const fanguoDefaultKeyword = "都市"

func (d *Downloader) fetchFanguoCatalogPage(ctx context.Context, page int, category string) ([]Drama, bool, error) {
	if page > 1 {
		return nil, false, nil
	}
	base := d.duanjuBaseURL(sourceFanguo)
	keyword := strings.TrimSpace(category)
	if keyword == "" {
		keyword = fanguoDefaultKeyword
	}
	address := base + "/xifan/search/getSearchList?" + url.Values{
		"reqType":            {"search"},
		"offset":             {"0"},
		"keyword":            {keyword},
		"quickEngineVersion": {"-1"},
		"scene":              {""},
	}.Encode()
	response, err := d.duanjuJSON(ctx, duanjuRequest{Source: sourceFanguo, Address: address, Referer: base + "/"})
	if err != nil {
		return nil, false, err
	}
	var items []Drama
	seen := map[string]bool{}
	for _, block := range duanjuFindList(duanjuFindMap(response, "result"), "elements") {
		mapped, ok := block.(map[string]any)
		if !ok {
			continue
		}
		for _, entry := range duanjuFindList(mapped, "contents") {
			content, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			drama := fanguoDramaFromNode(duanjuFindMap(content, "duanjuVo"), base)
			if drama.ID == "" || seen[drama.ID] {
				continue
			}
			seen[drama.ID] = true
			items = append(items, drama)
		}
	}
	return items, false, nil
}

func (d *Downloader) fetchFanguoDetail(ctx context.Context, sourceID string) (Drama, []Chapter, error) {
	base := d.duanjuBaseURL(sourceFanguo)
	duanjuID, source := sourceID, ""
	if id, rest, found := strings.Cut(sourceID, "#"); found {
		duanjuID, source = id, rest
	}
	address := base + "/xifan/drama/getDuanjuInfo?" + url.Values{
		"duanjuId": {duanjuID},
		"source":   {source},
	}.Encode()
	response, err := d.duanjuJSON(ctx, duanjuRequest{Source: sourceFanguo, Address: address, Referer: base + "/"})
	if err != nil {
		return Drama{}, nil, err
	}
	data := duanjuFindMap(response, "result")
	if data == nil {
		return Drama{}, nil, errors.New("饭果未返回剧集资料")
	}
	drama := Drama{
		ID:          providerDramaID(sourceFanguo, sourceID),
		Source:      sourceFanguo,
		SourceID:    sourceID,
		Title:       duanjuFindString(data, "title", "name"),
		Intro:       duanjuFindString(data, "description", "desc", "intro"),
		Cover:       duanjuCover(base, data, "coverImageUrl", "cover_image_url", "cover"),
		Category:    duanjuCSV(duanjuStringList(data["categories"])),
		Tags:        duanjuStringList(data["categories"]),
		ChannelName: duanjuSourceName(sourceFanguo),
		ReleaseStatus: duanjuReleaseStatus(
			duanjuFindString(data, "updateStatus"),
			duanjuFindInt(data, "total"), duanjuFindInt(data, "current"),
		),
	}
	var chapters []Chapter
	for index, entry := range duanjuFindList(data, "episodeList") {
		node, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		videoURL := duanjuFindString(node, "playUrl", "play_url", "videoUrl")
		if videoURL == "" {
			continue
		}
		number := duanjuFindInt(node, "index", "episode", "sort")
		if number <= 0 {
			number = index + 1
		}
		chapters = append(chapters, duanjuChapter(sourceFanguo, sourceID, number,
			duanjuFindString(node, "title", "name"), videoURL, "", base+"/"))
	}
	if len(chapters) == 0 {
		return drama, nil, errors.New("饭果未返回可播放分集")
	}
	sortDuanjuChapters(chapters)
	return drama, chapters, nil
}

func (d *Downloader) searchFanguo(ctx context.Context, query string) ([]Drama, error) {
	base := d.duanjuBaseURL(sourceFanguo)
	address := base + "/xifan/search/getSearchList?" + url.Values{
		"reqType":            {"search"},
		"offset":             {"0"},
		"keyword":            {query},
		"quickEngineVersion": {"-1"},
		"scene":              {""},
	}.Encode()
	response, err := d.duanjuJSON(ctx, duanjuRequest{Source: sourceFanguo, Address: address, Referer: base + "/"})
	if err != nil {
		return nil, err
	}
	var items []Drama
	seen := map[string]bool{}
	for _, block := range duanjuFindList(duanjuFindMap(response, "result"), "elements") {
		mapped, ok := block.(map[string]any)
		if !ok {
			continue
		}
		for _, entry := range duanjuFindList(mapped, "contents") {
			content, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			drama := fanguoDramaFromNode(duanjuFindMap(content, "duanjuVo"), base)
			if drama.ID == "" || seen[drama.ID] {
				continue
			}
			seen[drama.ID] = true
			items = append(items, drama)
		}
	}
	return items, nil
}

const (
	xingguoProductID = "2a8c14d1-72e7-498b-af23-381028eb47c0"
	xingguoVestID    = "2be070e0-c824-4d0e-a67a-8f688890cadb"
	xingguoToken     = "202509271001001446030204698626"
)

func xingguoQuery(resourceID, page, size string) url.Values {
	return url.Values{
		"productId":  {xingguoProductID},
		"vestId":     {xingguoVestID},
		"channel":    {"oppo19"},
		"osType":     {"android"},
		"version":    {"20"},
		"token":      {xingguoToken},
		"resourceId": {resourceID},
		"pageNum":    {page},
		"pageSize":   {size},
	}
}

func xingguoDramaFromNode(node map[string]any, base string) Drama {
	id := duanjuFindString(node, "id", "bookId")
	if id == "" {
		return Drama{}
	}
	// 星果把简介编码在 ID 中以携带到详情，此处沿用脚本约定。
	sourceKey := id
	if intro := duanjuFindString(node, "introduction"); intro != "" {
		sourceKey = id + "@" + intro
	}
	heat := duanjuFindInt(node, "heat")
	views := ""
	if heat > 0 {
		views = strconv.Itoa(heat) + "万播放"
	}
	return Drama{
		ID:           providerDramaID(sourceXingguo, sourceKey),
		Source:       sourceXingguo,
		SourceID:     sourceKey,
		Title:        duanjuFindString(node, "name", "title"),
		Intro:        duanjuFindString(node, "introduction", "desc"),
		Cover:        duanjuCover(base, node, "icon", "cover"),
		EpisodeCount: json.Number(strconv.Itoa(duanjuFindInt(node, "chapterCount", "total"))),
		Views:        views,
		ChannelName:  duanjuSourceName(sourceXingguo),
	}
}

func (d *Downloader) fetchXingguoCatalogPage(ctx context.Context, page int, category string) ([]Drama, bool, error) {
	base := d.duanjuBaseURL(sourceXingguo)
	resourceID := strings.TrimSpace(category)
	if resourceID == "" {
		resourceID = duanjuStaticCategories[sourceXingguo][0].ID
	}
	if !webProviderNumericID.MatchString(resourceID) {
		return nil, false, errors.New("星果分类无效")
	}
	address := base + "/novel-api/app/pageModel/getResourceById?" + xingguoQuery(resourceID, strconv.Itoa(page), "20").Encode()
	response, err := d.duanjuJSON(ctx, duanjuRequest{Source: sourceXingguo, Address: address, Referer: base + "/"})
	if err != nil {
		return nil, false, err
	}
	data := duanjuFindMap(response, "data")
	var items []Drama
	for _, entry := range duanjuFindList(data, "datalist") {
		node, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if drama := xingguoDramaFromNode(node, base); drama.ID != "" {
			items = append(items, drama)
		}
	}
	pageInfo := duanjuFindMap(data, "page")
	currentPage := duanjuFindInt(pageInfo, "currentPage")
	pageSize := duanjuFindInt(pageInfo, "pageSize")
	totalCount := duanjuFindInt(pageInfo, "totalCount")
	if currentPage <= 0 {
		currentPage = page
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	hasMore := len(items) >= pageSize
	if totalCount > 0 {
		hasMore = currentPage*pageSize < totalCount
	}
	if len(items) == 0 {
		hasMore = false
	}
	return items, hasMore, nil
}

func (d *Downloader) searchXingguo(ctx context.Context, query string) ([]Drama, error) {
	keyword := strings.TrimSpace(query)
	if keyword == "" {
		return nil, errors.New("请输入搜索关键词")
	}
	base := d.duanjuBaseURL(sourceXingguo)
	values := url.Values{
		"productId": {xingguoProductID},
		"vestId":    {xingguoVestID},
		"channel":   {"oppo19"},
		"osType":    {"android"},
		"version":   {"20"},
		"token":     {xingguoToken},
		"key":       {keyword},
		"pageNum":   {"1"},
		"pageSize":  {"20"},
	}
	address := base + "/novel-api/basedata/book/searchBook?" + values.Encode()
	response, err := d.duanjuJSON(ctx, duanjuRequest{Source: sourceXingguo, Address: address, Referer: base + "/"})
	if err != nil {
		return nil, err
	}
	data := duanjuFindMap(response, "data")
	var items []Drama
	seen := map[string]bool{}
	for _, entry := range duanjuFindList(data, "datalist") {
		node, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		drama := xingguoDramaFromNode(node, base)
		if drama.ID == "" || seen[drama.ID] {
			continue
		}
		seen[drama.ID] = true
		items = append(items, drama)
	}
	if len(items) == 0 {
		return nil, errors.New("星果未搜索到相关剧集")
	}
	return items, nil
}

func (d *Downloader) fetchXingguoDetail(ctx context.Context, sourceID string) (Drama, []Chapter, error) {
	base := d.duanjuBaseURL(sourceXingguo)
	bookID, intro, _ := strings.Cut(sourceID, "@")
	address := base + "/novel-api/basedata/book/getChapterList?" + url.Values{
		"bookId":    {bookID},
		"productId": {xingguoProductID},
		"vestId":    {xingguoVestID},
		"channel":   {"oppo19"},
		"osType":    {"android"},
		"version":   {"20"},
		"token":     {xingguoToken},
	}.Encode()
	response, err := d.duanjuJSON(ctx, duanjuRequest{Source: sourceXingguo, Address: address, Referer: base + "/"})
	if err != nil {
		return Drama{}, nil, err
	}
	drama := Drama{
		ID:          providerDramaID(sourceXingguo, sourceID),
		Source:      sourceXingguo,
		SourceID:    sourceID,
		Intro:       intro,
		ChannelName: duanjuSourceName(sourceXingguo),
	}
	var chapters []Chapter
	for index, entry := range duanjuFindList(response, "data") {
		node, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		videoURL := xingguoEpisodeURL(node)
		if videoURL == "" {
			continue
		}
		number := index + 1
		if parsed := duanjuFindInt(node, "chapterNum", "sort", "index"); parsed > 0 {
			number = parsed
		}
		chapters = append(chapters, duanjuChapter(sourceXingguo, sourceID, number, "", videoURL, "", base+"/"))
	}
	if len(chapters) == 0 {
		return drama, nil, errors.New("星果未返回可播放分集")
	}
	sortDuanjuChapters(chapters)
	drama.EpisodeCount = json.Number(strconv.Itoa(len(chapters)))
	return drama, chapters, nil
}

func xingguoEpisodeURL(node map[string]any) string {
	if direct := duanjuFindString(node, "shortPlayUrl", "playUrl", "url"); direct != "" {
		if strings.HasPrefix(direct, "http://img.novel.wsljf.xyz/") {
			return "https://" + strings.TrimPrefix(direct, "http://")
		}
		return direct
	}
	for _, listKey := range []string{"shortPlayList", "chapterShortPlayVoList"} {
		for _, entry := range duanjuFindList(node, listKey) {
			child, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			if address := xingguoEpisodeURL(child); address != "" {
				return address
			}
		}
	}
	return ""
}

func duanjuFormatCount(value int) string {
	if value <= 0 {
		return ""
	}
	return fmt.Sprintf("%d集", value)
}
