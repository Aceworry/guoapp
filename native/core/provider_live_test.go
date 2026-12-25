package core

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveProviderCatalogRankingDetailAndPlaybackSmoke(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true to touch live provider text APIs")
	}
	sources := []string{
		sourceMaoguo, sourceFanguo, sourceHeguo, sourceXingguo,
		sourceHuangju, sourceHuangguoVideo, sourceHuangguoAI, sourceCloudFront,
	}
	for _, source := range sources {
		t.Run(source, func(t *testing.T) {
			engine, err := newNativeEngine(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(engine.downloads.close)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			if err := engine.checkSource(ctx, source, nativeDrama{}, true); err != nil {
				t.Fatalf("%s live smoke failed: %v", source, err)
			}
		})
	}
}
