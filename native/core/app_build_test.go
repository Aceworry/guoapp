package core

import (
	"testing"
)

func TestNativeBuildAuthorization(t *testing.T) {
	for _, source := range []string{
		sourceMaoguo, sourceFanguo, sourceHeguo, sourceXingguo,
		sourceHuangju, sourceHuangguoVideo, sourceHuangguoAI, sourceCloudFront,
	} {
		if !nativeSourceAvailable(source) {
			t.Fatalf("expected active source %s to be available", source)
		}
		if err := nativeAuthorizeInput(nativeInput{Action: "catalog", Source: source}); err != nil {
			t.Fatalf("expected catalog authorized for %s: %v", source, err)
		}
	}
	for _, retired := range []string{"hongguo", "huangdou", "yeguo", "dsd", "sorani", "guipian", "hanxiaoquan", "yaguo", "guanguo", "huaguo", "niuguo", "wangguo", "faguo", "piguo", "wuguo"} {
		if nativeSourceAvailable(retired) {
			t.Fatalf("expected retired source %s to be unavailable", retired)
		}
		if err := nativeAuthorizeInput(nativeInput{Action: "catalog", Source: retired}); err == nil {
			t.Fatalf("expected catalog rejected for retired source %s", retired)
		}
	}
	for _, retiredAction := range []string{"recommendations", "cachedRecommendations", "suggestions", "danmaku"} {
		if err := nativeAuthorizeInput(nativeInput{Action: retiredAction}); err == nil {
			t.Fatalf("expected retired action %s rejected", retiredAction)
		}
	}
}
