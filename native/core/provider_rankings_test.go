package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type rankingTransport func(*http.Request) (*http.Response, error)

func (transport rankingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func rankingTestDownloader(t *testing.T, transport rankingTransport) *Downloader {
	t.Helper()
	return &Downloader{
		cfg:           Config{dataDir: t.TempDir(), Retries: 1, PageSize: 30, MaxPagesPerSort: 1},
		client:        &http.Client{Transport: transport},
		limiter:       newRequestLimiter(3, 0),
		providerHosts: map[string]string{},
	}
}

func rankingHTTPResponse(request *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func TestHuangguoRankingStructuredData(t *testing.T) {
	board, ok := findRankingBoard("huangguo-hot")
	if !ok {
		t.Fatal("huangguo-hot board missing")
	}
	d := rankingTestDownloader(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/api/ranks/hot" || request.Header.Get(huangguoAIHeaderPublic) != "1" {
			t.Fatalf("unexpected ranking request: %s hdr=%q", request.URL.String(), request.Header.Get(huangguoAIHeaderPublic))
		}
		return rankingHTTPResponse(request, 200, `{"status":1,"data":{"items":[{"video_id":"12","title":"测试榜一","episode_count":20,"score":"9.2","rank":1,"metric_label":"热度","metric_value":"50万"},{"video_id":"13","title":"测试榜二","episode_count":10,"rank":2}]}}`), nil
	})
	d.cfg.HuangguoAIURL = "https://mirror.example.test"
	page, err := d.fetchRankingPage(context.Background(), board, 1)
	if err != nil || len(page.Items) != 2 || page.Items[0].Drama.ID != "huangguoai:12" || page.Items[0].Metric != "热度 50万" {
		t.Fatalf("unexpected huangguoai ranking page: %+v %v", page, err)
	}
}

func TestRankingCacheAndStaleRecovery(t *testing.T) {
	board, _ := findRankingBoard("huangguo-recommend")
	calls := 0
	fail := false
	d := rankingTestDownloader(t, func(request *http.Request) (*http.Response, error) {
		calls++
		if fail {
			return rankingHTTPResponse(request, 502, "bad gateway"), nil
		}
		return rankingHTTPResponse(request, 200, `{"status":1,"data":{"items":[{"video_id":"21","title":"推荐一","rank":1}]}}`), nil
	})
	d.cfg.HuangguoAIURL = "https://mirror.example.test"
	first, err := d.loadRankingPage(context.Background(), board, 1, false)
	if err != nil || len(first.Items) != 1 || calls != 1 {
		t.Fatalf("initial ranking fetch failed: %+v %v calls=%d", first, err, calls)
	}
	second, err := d.loadRankingPage(context.Background(), board, 1, false)
	if err != nil || calls != 1 || second.Items[0].Drama.ID != "huangguoai:21" {
		t.Fatalf("ranking cache was not reused: %+v %v calls=%d", second, err, calls)
	}
	fail = true
	stale, err := d.loadRankingPage(context.Background(), board, 1, true)
	if err != nil || !stale.Stale || stale.Warning == "" || len(stale.Items) != 1 {
		t.Fatalf("stale recovery failed: %+v %v", stale, err)
	}
}

func TestHuangguoAIPublicJSONAndHuangjuLargeCategories(t *testing.T) {
	listJSON := json.RawMessage(`{"items":[{"id":"12","title":"测试剧","episode_count":21,"score":9.3,"is_finished":true,"tags":["AI"]}],"has_more":true}`)
	dramas, more, err := huangguoAIParseList(listJSON, "ai-duanju")
	if err != nil || !more || len(dramas) != 1 || dramas[0].ID != "huangguoai:12" || dramas[0].ReleaseStatus != "finished" {
		t.Fatalf("huangguoAIParseList failed: %+v more=%t err=%v", dramas, more, err)
	}
	detailJSON := json.RawMessage(`{"id":"12","title":"测试剧","episode_count":2,"episodes":[{"ep_num":1,"title":"第1集"},{"ep_num":2,"title":"第2集"}]}`)
	detail, chapters, err := huangguoAIDetailFrom(detailJSON, "12")
	if err != nil || detail.ID != "huangguoai:12" || len(chapters) != 2 || chapters[0].ID != "huangguoai:12:1" {
		t.Fatalf("huangguoAIDetailFrom failed: %+v chapters=%d err=%v", detail, len(chapters), err)
	}
	hosts := extractHuangguoAIMirrorHosts(`<a href="https://thu.example.cc/"></a><a href="https://huangguotv.github.io/"></a>`)
	if len(hosts) != 1 || hosts[0] != "https://thu.example.cc" {
		t.Fatalf("mirror host extraction failed: %v", hosts)
	}
	// Verify huangju /categories handles >300 entries cleanly (live API returns 442).
	rows := make([]map[string]any, 450)
	for i := range rows {
		rows[i] = map[string]any{"id": i + 1, "slug": fmt.Sprintf("cat-%d", i+1), "name": fmt.Sprintf("分类%d", i+1)}
	}
	catBytes, _ := json.Marshal(rows)
	d := rankingTestDownloader(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/auth/guest" {
			return rankingHTTPResponse(request, 200, `{"token":"tok"}`), nil
		}
		if request.URL.Path == "/categories" {
			return rankingHTTPResponse(request, 200, string(catBytes)), nil
		}
		return rankingHTTPResponse(request, 404, "not found"), nil
	})
	d.cfg.HuangjuAPIURL = "https://api.huangju.test"
	cats, err := d.fetchHuangjuCategories(context.Background())
	if err != nil || len(cats) < 450 || !strings.HasPrefix(cats[0].Name, "最") {
		t.Fatalf("huangju >300 categories failed: count=%d err=%v", len(cats), err)
	}
}
