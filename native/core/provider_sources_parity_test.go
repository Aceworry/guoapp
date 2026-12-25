package core

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestHuangjuPlaybackUsesSignedCookiesForPlaylist(t *testing.T) {
	var sawCookie bool
	var mediaURL string
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/guest":
			response.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(response, `{"token":"guest-token"}`)
		case "/play/episode-1":
			response.Header().Add("Set-Cookie", "CloudFront-Policy=policy; Path=/; Max-Age=3600")
			response.Header().Add("Set-Cookie", "CloudFront-Signature=signature; Path=/; Max-Age=3600")
			response.Header().Add("Set-Cookie", "CloudFront-Key-Pair-Id=keypair; Path=/; Max-Age=3600")
			response.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(response, `{"url":`+strconv.Quote(mediaURL)+`,"expiresAt":`+strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)+`}`)
		case "/media.m3u8":
			sawCookie = strings.Contains(request.Header.Get("Cookie"), "CloudFront-Policy=policy") &&
				strings.Contains(request.Header.Get("Cookie"), "CloudFront-Signature=signature") &&
				strings.Contains(request.Header.Get("Cookie"), "CloudFront-Key-Pair-Id=keypair")
			if !sawCookie {
				t.Fatalf("missing signed media cookies: %s", request.Header.Get("Cookie"))
			}
			response.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = io.WriteString(response, "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4,\nsegment.ts\n#EXT-X-ENDLIST\n")
		default:
			t.Fatalf("unexpected route: %s", request.URL.Path)
		}
	}))
	defer server.Close()
	mediaURL = server.URL + "/media.m3u8"
	d := &Downloader{cfg: Config{HuangjuAPIURL: server.URL, HuangjuURL: "https://huangju.test"}, client: server.Client(), limiter: newRequestLimiter(3, 0), providerHosts: map[string]string{}}
	media, err := d.resolveHuangjuMedia(context.Background(), Task{DramaID: providerDramaID(sourceHuangju, "sample-77"), Chapter: Chapter{ID: providerChapterID(sourceHuangju, "sample-77", "episode-1")}})
	if err != nil || !sawCookie || media.Playlist == "" || !strings.HasPrefix(media.Playlist, "#EXTM3U") {
		t.Fatalf("huangju playback was not resolved through signed playlist: %+v %v", media, err)
	}
}

func TestProviderMediaCredentialsLimitOrigin(t *testing.T) {
	credentials := &providerMediaCredentials{origin: "https://media.example.test", cookie: "Signed=fixture", referer: "https://source.example.test/page", userAgent: "Agent"}
	request, _ := http.NewRequest(http.MethodGet, "https://media.example.test/part", nil)
	if err := credentials.apply(request); err != nil || request.Header.Get("Cookie") != "Signed=fixture" || request.Header.Get("Origin") != "https://source.example.test" || request.Header.Get("User-Agent") != "Agent" {
		t.Fatal("credentials not applied on exact origin", err, request.Header)
	}
	other, _ := http.NewRequest(http.MethodGet, "https://media.example.test:444/part", nil)
	other.Header.Set("Cookie", "old=value")
	if err := credentials.apply(other); err != nil || other.Header.Get("Cookie") != "" {
		t.Fatal("credentials leaked to another origin", err, other.Header)
	}
}
