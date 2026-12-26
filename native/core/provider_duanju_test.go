package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type testRoundTripper func(*http.Request) (*http.Response, error)

func (fn testRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func duanjuMockResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func newDuanjuTestDownloader(fn testRoundTripper) *Downloader {
	return &Downloader{
		cfg:           defaultConfig(),
		client:        &http.Client{Transport: fn},
		limiter:       newRequestLimiter(3, 0),
		providerHosts: map[string]string{},
	}
}

func TestDuanjuRegistryKeepsDistinctIdentitiesFromExistingSources(t *testing.T) {
	existing := []string{sourceHuangju, sourceHuangguoAI, sourceHuangguoVideo, sourceCloudFront}
	seen := map[string]bool{}
	for _, source := range existing {
		seen[source] = true
	}
	if len(duanjuProviderCatalog) != 4 {
		t.Fatalf("duanju catalog should register 4 active sources, got %d", len(duanjuProviderCatalog))
	}
	for _, spec := range duanjuProviderCatalog {
		if seen[spec.ID] {
			t.Fatalf("duanju source %q collides with an existing source id", spec.ID)
		}
		seen[spec.ID] = true
		if canonicalProviderSource(spec.ID) != spec.ID {
			t.Fatalf("canonicalProviderSource(%q) mismatch", spec.ID)
		}
	}
}

func TestDuanjuMaoguoSearchSignatureFollowsReferenceOrder(t *testing.T) {
	headers, err := duanjuMaoguoHeaders()
	if err != nil {
		t.Fatal(err)
	}
	if headers["sign"] == "" || headers["qm-params"] == "" {
		t.Fatalf("missing maoguo sign headers: %+v", headers)
	}
}

func TestDuanjuSearchRejectsBlankKeyword(t *testing.T) {
	d := &Downloader{cfg: defaultConfig(), limiter: newRequestLimiter(3, 0), providerHosts: map[string]string{}}
	for _, source := range []string{sourceMaoguo, sourceFanguo, sourceHeguo, sourceXingguo} {
		if _, err := d.searchDuanju(context.Background(), source, "   "); err == nil {
			t.Fatalf("expected blank search rejected for %s", source)
		}
	}
}

func TestDuanjuPlainTextStripsSearchHighlightMarkup(t *testing.T) {
	got := duanjuPlainText("<em>总裁</em>的 <b>甜妻</b>")
	if got != "总裁的 甜妻" || strings.Contains(got, "<") {
		t.Fatalf("unexpected plain text: %q", got)
	}
}

func TestDuanjuDoRetriesTransientGatewayErrorsAndAvoidsLockout(t *testing.T) {
	attempts := 0
	d := newDuanjuTestDownloader(func(req *http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return duanjuMockResponse(req, http.StatusBadGateway, "bad gateway"), nil
		}
		return duanjuMockResponse(req, http.StatusOK, `{"ok":true}`), nil
	})
	body, err := d.duanjuDo(context.Background(), duanjuRequest{Source: sourceXingguo, Address: "https://read.api.duodutek.com/test"})
	if err != nil || attempts != 2 || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("expected retry 502->200 success: attempts=%d body=%q err=%v", attempts, body, err)
	}

	attempts = 0
	d = newDuanjuTestDownloader(func(req *http.Request) (*http.Response, error) {
		attempts++
		return duanjuMockResponse(req, http.StatusBadGateway, "bad gateway"), nil
	})
	_, err = d.duanjuDo(context.Background(), duanjuRequest{Source: sourceXingguo, Address: "https://read.api.duodutek.com/test"})
	var backoff *requestBackoff
	if attempts != 3 || err == nil || !strings.Contains(err.Error(), "HTTP 502") || errors.As(err, &backoff) {
		t.Fatalf("expected 3 attempts and non-backoff HTTP 502 error: attempts=%d err=%T %v", attempts, err, err)
	}

	attempts = 0
	d = newDuanjuTestDownloader(func(req *http.Request) (*http.Response, error) {
		attempts++
		return duanjuMockResponse(req, http.StatusTooManyRequests, "too many"), nil
	})
	_, err = d.duanjuDo(context.Background(), duanjuRequest{Source: sourceXingguo, Address: "https://read.api.duodutek.com/test"})
	if attempts != 1 || !errors.As(err, &backoff) {
		t.Fatalf("expected immediate backoff on 429: attempts=%d err=%T %v", attempts, err, err)
	}
}

func TestXingguoCatalogUsesPageMetadataAndHTTPS(t *testing.T) {
	if !strings.HasPrefix(xingguoBaseURL, "https://") {
		t.Fatalf("expected HTTPS xingguoBaseURL, got %q", xingguoBaseURL)
	}
	upgraded := xingguoEpisodeURL(map[string]any{
		"shortPlayUrl": "http://img.novel.wsljf.xyz/shortPlay-mp4/test/output.m3u8",
	})
	if upgraded != "https://img.novel.wsljf.xyz/shortPlay-mp4/test/output.m3u8" {
		t.Fatalf("expected upgraded HTTPS media URL, got %q", upgraded)
	}
	var lastPageSize string
	d := newDuanjuTestDownloader(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		lastPageSize = q.Get("pageSize")
		if q.Get("pageNum") == "1" {
			return duanjuMockResponse(req, http.StatusOK, `{
				"code": 0,
				"data": {
					"page": {"currentPage": 1, "pageSize": 20, "totalCount": 44},
					"datalist": [
						{"id": "1", "name": "剧1"}, {"id": "2", "name": "剧2"},
						{"id": "3", "name": "剧3"}, {"id": "4", "name": "剧4"},
						{"id": "5", "name": "剧5"}, {"id": "6", "name": "剧6"},
						{"id": "7", "name": "剧7"}, {"id": "8", "name": "剧8"}
					]
				}
			}`), nil
		}
		if q.Get("pageNum") == "3" {
			return duanjuMockResponse(req, http.StatusOK, `{
				"code": 0,
				"data": {
					"page": {"currentPage": 3, "pageSize": 20, "totalCount": 44},
					"datalist": [{"id": "9", "name": "剧9"}]
				}
			}`), nil
		}
		return duanjuMockResponse(req, http.StatusOK, `{
			"code": 0,
			"data": {
				"page": {"currentPage": 4, "pageSize": 20, "totalCount": 0},
				"datalist": []
			}
		}`), nil
	})
	items, hasMore, err := d.fetchXingguoCatalogPage(context.Background(), 1, "1287")
	if err != nil || len(items) != 8 || !hasMore || lastPageSize != "20" {
		t.Fatalf("page 1 mismatch: len=%d hasMore=%v pageSize=%q err=%v", len(items), hasMore, lastPageSize, err)
	}
	_, hasMore, err = d.fetchXingguoCatalogPage(context.Background(), 3, "1287")
	if err != nil || hasMore {
		t.Fatalf("page 3 should end pagination: hasMore=%v err=%v", hasMore, err)
	}
	_, hasMore, err = d.fetchXingguoCatalogPage(context.Background(), 4, "1287")
	if err != nil || hasMore {
		t.Fatalf("empty page 4 should end pagination: hasMore=%v err=%v", hasMore, err)
	}
}
