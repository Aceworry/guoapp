package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var huangguoAIDefaultMirrors = []string{
	"https://thu.tsfvpxodxtk.cc",
	"https://fdu.tegwqhtf.cc",
	"https://thu.lbvrhyir.cc",
	"https://pku.tegwqhtf.cc",
}

var huangguoAIReleasePages = []string{
	"https://huangguotv.github.io/",
	"https://huangguo88.pages.dev/",
	"https://huangguotv.gitlab.io/",
}

var huangguoAIExcludedHostSuffixes = []string{
	"github.io",
	"github.com",
	"gitlab.io",
	"gitlab.com",
	"pages.dev",
	"cloudflare.com",
	"googleapis.com",
	"gstatic.com",
	"googletagmanager.com",
	"google-analytics.com",
	"w3.org",
	"t.me",
	"telegram.org",
	"jsdelivr.net",
}

const (
	huangguoAIMirrorCacheFile = "huangguoai-mirrors.json"
	huangguoAIMirrorProbePath = "/api/videos?sort=hot&page=1&size=1"
	huangguoAIMirrorCacheMax  = 16
	huangguoAIMirrorCacheTTL  = 24 * time.Hour
	huangguoAIDiscoveryGap    = 2 * time.Minute
	huangguoAIHeaderPublic    = "X-HG-Public-JSON"
)

var (
	reHuangguoAIHost      = regexp.MustCompile(`(?i)https?://([a-z0-9][a-z0-9.-]{3,80}\.[a-z]{2,})`)
	reHuangguoAIScriptSrc = regexp.MustCompile(`(?is)<script\b[^>]*\bsrc=["']([^"']+)["']`)
)

type huangguoAIEnvelope struct {
	Status int             `json:"status"`
	Msg    string          `json:"msg"`
	Data   json.RawMessage `json:"data"`
}

type huangguoAIMirrorCache struct {
	Hosts     []string  `json:"hosts"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type huangguoAIClient struct {
	d            *Downloader
	probe        func(ctx context.Context, base string) bool
	mirrors      []string
	releasePages []string
	httpClient   *http.Client
}

func newHuangguoAIClient(d *Downloader) *huangguoAIClient {
	return &huangguoAIClient{d: d}
}

func (c *huangguoAIClient) defaultMirrors() []string {
	if c.mirrors != nil {
		return c.mirrors
	}
	return huangguoAIDefaultMirrors
}

func (c *huangguoAIClient) pages() []string {
	if c.releasePages != nil {
		return c.releasePages
	}
	return huangguoAIReleasePages
}

func (c *huangguoAIClient) configured() bool {
	return strings.TrimSpace(c.d.cfg.HuangguoAIURL) != ""
}

func (c *huangguoAIClient) clientWithTimeout(timeout time.Duration) *http.Client {
	if c.httpClient != nil {
		return c.httpClient
	}
	if c.configured() && c.d.client != nil {
		return c.d.client
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func appendUniqueString(list []string, value string) []string {
	if value == "" {
		return list
	}
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func normalizeHuangguoAIMirrorBase(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

func isHuangguoAIExcludedMirrorHost(host string) bool {
	host = strings.ToLower(host)
	if host == "" || strings.ContainsAny(host, " _") {
		return true
	}
	for _, suffix := range huangguoAIExcludedHostSuffixes {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}

func extractHuangguoAIMirrorHosts(body string) []string {
	var out []string
	for _, m := range reHuangguoAIHost.FindAllStringSubmatch(body, -1) {
		host := strings.ToLower(m[1])
		if isHuangguoAIExcludedMirrorHost(host) {
			continue
		}
		out = appendUniqueString(out, "https://"+host)
	}
	return out
}

func huangguoAIReleaseScriptURLs(page, body string) []string {
	base, err := url.Parse(page)
	if err != nil || base.Host == "" {
		return nil
	}
	var out []string
	for _, m := range reHuangguoAIScriptSrc.FindAllStringSubmatch(body, -1) {
		ref := strings.TrimSpace(m[1])
		if ref == "" {
			continue
		}
		u, err := url.Parse(ref)
		if err != nil {
			continue
		}
		resolved := base.ResolveReference(u)
		if (resolved.Scheme != "https" && resolved.Scheme != "http") || !strings.EqualFold(resolved.Host, base.Host) {
			continue
		}
		resolved.Fragment = ""
		out = appendUniqueString(out, resolved.String())
	}
	return out
}

func (c *huangguoAIClient) mirrorCachePath() string {
	if c.d.cfg.dataDir == "" || c.configured() {
		return ""
	}
	return filepath.Join(c.d.cfg.dataDir, huangguoAIMirrorCacheFile)
}

func (c *huangguoAIClient) loadMirrorCache() []string {
	path := c.mirrorCachePath()
	if path == "" {
		return nil
	}
	body, err := os.ReadFile(path)
	if err != nil || len(body) == 0 || len(body) > 64<<10 {
		return nil
	}
	var cache huangguoAIMirrorCache
	if json.Unmarshal(body, &cache) != nil {
		return nil
	}
	age := time.Since(cache.UpdatedAt)
	if cache.UpdatedAt.IsZero() || age < 0 || age > huangguoAIMirrorCacheTTL {
		return nil
	}
	return cache.Hosts
}

func (c *huangguoAIClient) saveMirrorCache(hosts []string) {
	path := c.mirrorCachePath()
	if path == "" {
		return
	}
	if len(hosts) > huangguoAIMirrorCacheMax {
		hosts = hosts[:huangguoAIMirrorCacheMax]
	}
	raw, err := json.Marshal(huangguoAIMirrorCache{Hosts: hosts, UpdatedAt: time.Now()})
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o600)
}

func (c *huangguoAIClient) cachedMirrors() []string {
	c.d.providerMu.Lock()
	var cached []string
	if c.d.discoveredProviderHosts != nil {
		cached = append(cached, c.d.discoveredProviderHosts[sourceHuangguoAI]...)
	}
	c.d.providerMu.Unlock()
	for _, h := range c.loadMirrorCache() {
		cached = appendUniqueString(cached, h)
	}
	out := make([]string, 0, len(cached))
	for _, h := range cached {
		if base := normalizeHuangguoAIMirrorBase(h); base != "" {
			out = appendUniqueString(out, base)
		}
	}
	return out
}

func (c *huangguoAIClient) candidates() []string {
	var out []string
	add := func(raw string) {
		if norm := normalizeHuangguoAIMirrorBase(raw); norm != "" {
			out = appendUniqueString(out, norm)
		}
	}
	if c.configured() {
		add(c.d.cfg.HuangguoAIURL)
		return out
	}
	c.d.providerMu.Lock()
	preferred := c.d.providerHosts[sourceHuangguoAI]
	c.d.providerMu.Unlock()
	add(preferred)
	for _, h := range c.cachedMirrors() {
		add(h)
	}
	for _, m := range c.defaultMirrors() {
		add(m)
	}
	return out
}

func (c *huangguoAIClient) remember(base string) {
	if base == "" || c.configured() {
		return
	}
	base = strings.TrimRight(base, "/")
	c.d.providerMu.Lock()
	if c.d.providerHosts == nil {
		c.d.providerHosts = map[string]string{}
	}
	c.d.providerHosts[sourceHuangguoAI] = base
	c.d.providerMu.Unlock()
}

func (c *huangguoAIClient) getSmall(ctx context.Context, rawURL string, limit int64, timeout time.Duration) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/javascript,*/*")
	resp, err := c.clientWithTimeout(timeout).Do(req)
	if err != nil {
		return "", false
	}
	b, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	closeErr := resp.Body.Close()
	if readErr != nil || closeErr != nil || resp.StatusCode != http.StatusOK || len(b) == 0 || int64(len(b)) > limit {
		return "", false
	}
	return string(b), true
}

func (c *huangguoAIClient) probeMirror(ctx context.Context, base string) bool {
	if c.probe != nil {
		return c.probe(ctx, base)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+huangguoAIMirrorProbePath, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set(huangguoAIHeaderPublic, "1")
	resp, err := c.clientWithTimeout(5 * time.Second).Do(req)
	if err != nil {
		return false
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	closeErr := resp.Body.Close()
	if readErr != nil || closeErr != nil || resp.StatusCode != http.StatusOK || len(raw) == 0 {
		return false
	}
	var env huangguoAIEnvelope
	return json.Unmarshal(raw, &env) == nil && env.Status == 1
}

func (c *huangguoAIClient) discoverMirrors(ctx context.Context, skip []string) []string {
	if c.configured() {
		return nil
	}
	c.d.providerMu.Lock()
	if !c.d.huangguoAIDiscoveryAt.IsZero() && time.Since(c.d.huangguoAIDiscoveryAt) < huangguoAIDiscoveryGap {
		c.d.providerMu.Unlock()
		return nil
	}
	c.d.huangguoAIDiscoveryAt = time.Now()
	c.d.providerMu.Unlock()

	seen := map[string]bool{}
	for _, s := range skip {
		seen[s] = true
	}
	var discovered []string
	for _, page := range c.pages() {
		if ctx.Err() != nil {
			break
		}
		body, ok := c.getSmall(ctx, page, 512<<10, 6*time.Second)
		if !ok {
			continue
		}
		candidates := extractHuangguoAIMirrorHosts(body)
		for _, scriptURL := range huangguoAIReleaseScriptURLs(page, body) {
			if scriptBody, ok := c.getSmall(ctx, scriptURL, 512<<10, 6*time.Second); ok {
				for _, h := range extractHuangguoAIMirrorHosts(scriptBody) {
					candidates = appendUniqueString(candidates, h)
				}
			}
		}
		for _, host := range candidates {
			if seen[host] || len(discovered) >= huangguoAIMirrorCacheMax {
				continue
			}
			seen[host] = true
			if c.probeMirror(ctx, host) {
				discovered = append(discovered, host)
			}
		}
		if len(discovered) > 0 {
			break
		}
	}
	if len(discovered) > 0 {
		c.d.providerMu.Lock()
		if c.d.discoveredProviderHosts == nil {
			c.d.discoveredProviderHosts = map[string][]string{}
		}
		c.d.discoveredProviderHosts[sourceHuangguoAI] = discovered
		c.d.providerMu.Unlock()
		c.saveMirrorCache(discovered)
	}
	return discovered
}

func (c *huangguoAIClient) requestOnce(ctx context.Context, base, method, path string, body []byte) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set(huangguoAIHeaderPublic, "1")
	req.Header.Set("Referer", base+"/")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.clientWithTimeout(8 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	observeSourceResponse(ctx, resp)
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s HTTP %d", req.URL.Hostname(), resp.StatusCode)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("%s 返回空响应", req.URL.Hostname())
	}
	var env huangguoAIEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("%s 返回格式异常", req.URL.Hostname())
	}
	if env.Status != 1 {
		if env.Msg != "" {
			return nil, fmt.Errorf("黄果 AI: %s", truncate(env.Msg, 80))
		}
		return nil, fmt.Errorf("%s 接口状态异常", req.URL.Hostname())
	}
	if len(env.Data) == 0 {
		return json.RawMessage("null"), nil
	}
	return env.Data, nil
}

func (c *huangguoAIClient) api(ctx context.Context, method, path string, body []byte) (json.RawMessage, error) {
	candidates := c.candidates()
	var lastErr error
	for _, base := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := c.requestOnce(ctx, base, method, path, body)
		if err == nil {
			c.remember(base)
			return data, nil
		}
		lastErr = err
	}
	for _, base := range c.discoverMirrors(ctx, candidates) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := c.requestOnce(ctx, base, method, path, body)
		if err == nil {
			c.remember(base)
			return data, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("黄果 AI 暂无可用镜像域名")
	}
	return nil, lastErr
}

func huangguoAIParseList(raw json.RawMessage, defaultCategory string) ([]Drama, bool, error) {
	var data struct {
		Items   []map[string]any `json:"items"`
		HasMore *bool            `json:"has_more"`
		Page    int              `json:"page"`
		Total   int              `json:"total"`
		Size    int              `json:"size"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, false, errors.New("黄果 AI 列表数据格式无效")
	}
	items := make([]Drama, 0, len(data.Items))
	for _, row := range data.Items {
		id := firstNonEmpty(mapString(row, "id"), mapString(row, "video_id"))
		title := firstNonEmpty(mapString(row, "title"), mapString(row, "name"))
		if id == "" || title == "" {
			continue
		}
		count := firstNonEmpty(mapString(row, "episode_count"), huangguoMapEpisodes(row))
		score := mapString(row, "score")
		if score != "" && !strings.Contains(score, "分") {
			score += "分"
		}
		finished := strings.EqualFold(mapString(row, "is_finished"), "true") || mapString(row, "is_finished") == "1"
		releaseStatus := "ongoing"
		if finished {
			releaseStatus = "finished"
		}
		category := firstNonEmpty(mapString(row, "cate_name"), defaultCategory, "AI 短剧")
		items = append(items, Drama{
			ID:            providerDramaID(sourceHuangguoAI, id),
			Source:        sourceHuangguoAI,
			SourceID:      id,
			Title:         title,
			Name:          title,
			Desc:          firstNonEmpty(mapString(row, "description"), mapString(row, "intro")),
			Intro:         firstNonEmpty(mapString(row, "description"), mapString(row, "intro")),
			Cover:         mapString(row, "cover"),
			CoverURL:      mapString(row, "cover"),
			TotalEpisode:  count,
			EpisodeCount:  count,
			Score:         score,
			Tags:          mapStringSlice(row, "tags"),
			CategoryName:  category,
			ChannelName:   "黄果 AI",
			ReleaseStatus: releaseStatus,
		})
	}
	hasMore := len(items) >= 24
	if data.HasMore != nil {
		hasMore = *data.HasMore
	} else if data.Total > 0 && data.Size > 0 && data.Page > 0 {
		hasMore = data.Page*data.Size < data.Total
	}
	return items, hasMore, nil
}

func (c *huangguoAIClient) fetchList(ctx context.Context, page int, category string) ([]Drama, bool, error) {
	if page < 1 {
		page = 1
	}
	var path string
	if category == "" {
		path = fmt.Sprintf("/api/videos?sort=hot&page=%d&size=24", page)
	} else {
		path = fmt.Sprintf("/api/videos/category/%s?sort=hot&page=%d&size=24", url.PathEscape(category), page)
	}
	raw, err := c.api(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, false, err
	}
	return huangguoAIParseList(raw, category)
}

func huangguoAIDetailFrom(data json.RawMessage, sourceID string) (Drama, []Chapter, error) {
	var d struct {
		ID            any      `json:"id"`
		Title         string   `json:"title"`
		Cover         string   `json:"cover"`
		Description   string   `json:"description"`
		Score         any      `json:"score"`
		Tags          []string `json:"tags"`
		EpisodeCount  any      `json:"episode_count"`
		TotalEpisodes any      `json:"total_episodes"`
		IsFinished    any      `json:"is_finished"`
		Episodes      []struct {
			EpNum    int    `json:"ep_num"`
			Title    string `json:"title"`
			Duration any    `json:"duration"`
			Status   any    `json:"status"`
		} `json:"episodes"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return Drama{}, nil, errors.New("黄果 AI 详情数据格式无效")
	}
	if strings.TrimSpace(d.Title) == "" {
		d.Title = "短剧"
	}
	count := firstNonEmpty(fmt.Sprint(d.EpisodeCount), fmt.Sprint(d.TotalEpisodes))
	if count == "<nil>" || count == "" || count == "0" {
		count = strconv.Itoa(len(d.Episodes))
	}
	finished := d.IsFinished == true
	releaseStatus := "ongoing"
	if finished {
		releaseStatus = "finished"
	}
	score := fmt.Sprint(d.Score)
	if score == "<nil>" {
		score = ""
	}
	if score != "" && !strings.Contains(score, "分") {
		score += "分"
	}
	drama := Drama{
		ID:            providerDramaID(sourceHuangguoAI, sourceID),
		Source:        sourceHuangguoAI,
		SourceID:      sourceID,
		Title:         d.Title,
		Name:          d.Title,
		Desc:          d.Description,
		Intro:         d.Description,
		Cover:         d.Cover,
		CoverURL:      d.Cover,
		TotalEpisode:  count,
		EpisodeCount:  count,
		CategoryName:  "AI 短剧",
		ChannelName:   "黄果 AI",
		Score:         score,
		Tags:          d.Tags,
		ReleaseStatus: releaseStatus,
	}
	chapters := make([]Chapter, 0, len(d.Episodes))
	for _, ep := range d.Episodes {
		if ep.EpNum <= 0 {
			continue
		}
		title := strings.TrimSpace(ep.Title)
		if title == "" {
			title = fmt.Sprintf("第%d集", ep.EpNum)
		}
		epNum := strconv.Itoa(ep.EpNum)
		chapters = append(chapters, Chapter{
			ID:             providerChapterID(sourceHuangguoAI, sourceID, epNum),
			Source:         sourceHuangguoAI,
			Title:          title,
			CurrentEpisode: json.RawMessage(epNum),
		})
	}
	if len(chapters) == 0 {
		return drama, nil, nil
	}
	sortProviderChapters(chapters)
	return drama, uniqueChapters(chapters), nil
}

func (c *huangguoAIClient) fetchDetail(ctx context.Context, sourceID string) (Drama, []Chapter, error) {
	sourceID = strings.TrimPrefix(strings.Trim(strings.TrimSpace(sourceID), "/"), "detail/")
	if sourceID == "" {
		return Drama{}, nil, errors.New("无效的黄果 AI 剧集 ID")
	}
	raw, err := c.api(ctx, http.MethodGet, "/api/videos/"+url.PathEscape(sourceID), nil)
	if err != nil {
		return Drama{}, nil, err
	}
	return huangguoAIDetailFrom(raw, sourceID)
}

func (d *Downloader) resolveHuangguoAIMedia(ctx context.Context, sourceID, epNum string) (providerMedia, error) {
	if epNum == "" {
		return providerMedia{}, errors.New("黄果 AI 集数无效")
	}
	c := newHuangguoAIClient(d)
	path := "/api/videos/" + url.PathEscape(sourceID) + "/episodes/" + url.PathEscape(epNum) + "/playback"
	raw, err := c.api(ctx, http.MethodPost, path, []byte("{}"))
	if err != nil {
		return providerMedia{}, err
	}
	var payload struct {
		Streams map[string]string `json:"streams"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Streams == nil {
		return providerMedia{}, errors.New("黄果 AI 未返回有效播放地址")
	}
	pick := firstNonEmpty(payload.Streams["main"], payload.Streams["hevc"], payload.Streams["preview"])
	if pick == "" {
		return providerMedia{}, errors.New("黄果 AI 当前剧集未返回播放地址")
	}
	u, err := url.Parse(pick)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return providerMedia{}, errors.New("黄果 AI 播放地址格式无效")
	}
	referer := huangguoAIDefaultMirrors[0] + "/"
	d.providerMu.Lock()
	if preferred := d.providerHosts[sourceHuangguoAI]; preferred != "" {
		referer = strings.TrimRight(preferred, "/") + "/"
	} else if configured := strings.TrimRight(strings.TrimSpace(d.cfg.HuangguoAIURL), "/"); configured != "" {
		referer = configured + "/"
	}
	d.providerMu.Unlock()
	media := providerMedia{URL: u.String(), Referer: referer}
	var playlist, finalURL string
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt) * 350 * time.Millisecond):
			case <-ctx.Done():
				return providerMedia{}, ctx.Err()
			}
		}
		playlist, finalURL, lastErr = d.fetchMediaPlaylist(ctx, media.URL, media.Referer)
		if lastErr == nil {
			break
		}
	}
	if lastErr != nil {
		return providerMedia{}, fmt.Errorf("黄果 AI 获取播放列表失败: %v", lastErr)
	}
	if !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(playlist, "\ufeff")), "#EXTM3U") {
		return providerMedia{}, errors.New("黄果 AI 未返回有效 M3U8，链接可能已失效")
	}
	media.Playlist = playlist
	media.URL = finalURL
	if dur := m3u8Duration(playlist); dur > 0 {
		media.Duration = dur
	}
	return media, nil
}

func (c *huangguoAIClient) fetchRanking(ctx context.Context, board rankingBoard, page int) (rankingPage, error) {
	if page != 1 {
		return rankingPage{}, errors.New("该榜单只有一页")
	}
	raw, err := c.api(ctx, http.MethodGet, "/api/ranks/"+board.path, nil)
	if err != nil {
		return rankingPage{}, err
	}
	var data struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(raw, &data); err != nil || len(data.Items) == 0 {
		return rankingPage{}, errors.New("黄果 AI 未返回有效榜单")
	}
	result := rankingPage{Items: make([]rankingItem, 0, len(data.Items)), TotalPages: 1}
	for i, row := range data.Items {
		id := firstNonEmpty(mapString(row, "video_id"), mapString(row, "id"))
		if id == "" || !rankingSourceID.MatchString(id) {
			continue
		}
		title := firstNonEmpty(mapString(row, "title"), mapString(row, "name"))
		if title == "" {
			continue
		}
		count := firstNonEmpty(mapString(row, "episode_count"), huangguoMapEpisodes(row))
		score := mapString(row, "score")
		if score != "" && !strings.Contains(score, "分") {
			score += "分"
		}
		finished := strings.EqualFold(mapString(row, "is_finished"), "true") || mapString(row, "is_finished") == "1"
		releaseStatus := "ongoing"
		if finished {
			releaseStatus = "finished"
		}
		drama := Drama{
			ID:            providerDramaID(sourceHuangguoAI, id),
			Source:        sourceHuangguoAI,
			SourceID:      id,
			Title:         title,
			Name:          title,
			Cover:         mapString(row, "cover"),
			CoverURL:      mapString(row, "cover"),
			TotalEpisode:  count,
			EpisodeCount:  count,
			Score:         score,
			Tags:          mapStringSlice(row, "tags"),
			CategoryName:  mapString(row, "cate_name"),
			ChannelName:   "黄果 AI",
			ReleaseStatus: releaseStatus,
		}
		rank := i + 1
		if n, err := strconv.Atoi(mapString(row, "rank")); err == nil && n > 0 {
			rank = n
		}
		metric := ""
		if label := mapString(row, "metric_label"); label != "" {
			metric = label + " " + mapString(row, "metric_value")
		}
		result.Items = append(result.Items, rankingItem{Rank: rank, Drama: rankingDramaWithoutImages(drama), Metric: strings.TrimSpace(metric)})
	}
	if len(result.Items) == 0 {
		return rankingPage{}, errors.New("黄果 AI 榜单数据无效")
	}
	return result, nil
}
