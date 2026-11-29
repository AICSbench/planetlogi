package tts

import (
	"fmt"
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

func TestCacheEvictsOldEntries(t *testing.T) {
	svc := NewService("")
	for i := 0; i <= maxCachedObjects; i++ {
		svc.Synthesize(fmt.Sprintf("question %d", i), "en")
	}
	if got := svc.Metrics().CachedObjects; got != maxCachedObjects {
		t.Fatalf("cache size = %d, want %d", got, maxCachedObjects)
	}
	if svc.Synthesize("question 0", "en").CacheHit {
		t.Fatal("oldest cached item should have been evicted")
	}
}

func TestVerbalizeUnspacedOperators(t *testing.T) {
	for _, tc := range []struct{ input, locale, want string }{
		{"3+4=7", "en", "3 plus 4 equals 7"},
		{"3−1=2", "id", "3 dikurangi 1 sama dengan 2"},
		{"1/2+1/4", "en", "one half plus one quarter"},
		{"child-friendly", "en", "child-friendly"},
		{"Grades 1-6 on 2026-11-29", "en", "Grades 1-6 on 2026-11-29"},
		{"Kelas 1-6 pada 2026-11-29", "id", "Kelas 1-6 pada 2026-11-29"},
		{"3 - 1 = 2", "en", "3 minus 1 equals 2"},
		{"3 − 1 = 2", "id", "3 dikurangi 1 sama dengan 2"},
		{"3-1", "en", "3-1"},
		{"1/2.5", "en", "1/2 point 5"},
		{"1,5/2", "id", "1 koma 5/2"},
	} {
		if got := VerbalizeMath(tc.input, tc.locale); got != tc.want {
			t.Errorf("%q (%s): got %q, want %q", tc.input, tc.locale, got, tc.want)
		}
	}
}
