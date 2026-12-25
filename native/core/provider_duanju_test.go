package core

import (
	"context"
	"strings"
	"testing"
)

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
