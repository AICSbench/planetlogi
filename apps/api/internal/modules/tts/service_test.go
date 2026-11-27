package tts

import (
	"strings"
	"testing"
)

func TestMathVerbalizerBilingualAndCacheHitRate(t *testing.T) {
	en := VerbalizeMath("3/4 + 1/4 = 1", "en")
	if !strings.Contains(en, "three quarters") || !strings.Contains(en, "plus") || !strings.Contains(en, "one quarter") {
		t.Fatalf("unexpected EN verbalization: %q", en)
	}

	id := VerbalizeMath("3/4 + 2,5 = 3,25", "id")
	if !strings.Contains(id, "3 per 4") || !strings.Contains(id, "ditambah") || !strings.Contains(id, "2 koma 5") {
		t.Fatalf("unexpected ID verbalization: %q", id)
	}

	// Verify >95% cache hit rate on repeated TTS synthesis
	svc := NewService("https://cdn.planetlogi.com/tts")
	for i := 0; i < 100; i++ {
		res := svc.Synthesize("3/4 + 1/4 = 1", "en")
		if i == 0 && res.CacheHit {
			t.Fatalf("first request should be a cache miss")
		}
		if i > 0 && !res.CacheHit {
			t.Fatalf("repeat request %d should be a cache hit", i)
		}
	}
	metrics := svc.Metrics()
	if metrics.HitRatePct < 95.0 {
		t.Fatalf("expected >95%% TTS cache hit rate, got %.2f%%", metrics.HitRatePct)
	}
}
