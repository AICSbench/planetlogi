package tts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
)

type SynthesizeResult struct {
	Hash         string `json:"hash"`
	Locale       string `json:"locale"`
	VoiceID      string `json:"voiceId"`
	Verbalized   string `json:"verbalized"`
	AudioURL     string `json:"audioUrl"`
	CacheHit     bool   `json:"cacheHit"`
	CacheControl string `json:"cacheControl"`
	FallbackMode string `json:"fallbackMode"` // NEURAL_CDN | WEB_SPEECH_API
}

type CacheMetrics struct {
	TotalRequests int64   `json:"totalRequests"`
	CacheHits     int64   `json:"cacheHits"`
	HitRatePct    float64 `json:"hitRatePct"`
	CachedObjects int     `json:"cachedObjects"`
}

type Service struct {
	mu         sync.Mutex
	cdnBaseURL string
	cache      map[string]SynthesizeResult
	cacheOrder []string
	totalReq   int64
	cacheHits  int64
}

const maxCachedObjects = 1024

func NewService(cdnBaseURL string) *Service {
	if cdnBaseURL == "" {
		cdnBaseURL = "https://cdn.planetlogi.com/tts"
	}
	return &Service{
		cdnBaseURL: strings.TrimRight(cdnBaseURL, "/"),
		cache:      make(map[string]SynthesizeResult),
	}
}

var (
	fractionRe = regexp.MustCompile(`\b(\d+)\s*/\s*(\d+)\b`)
	decimalRe  = regexp.MustCompile(`\b(\d+)[.,](\d+)\b`)
	operatorRe = regexp.MustCompile(`(\d)(\s*[+−×*÷=]\s*|\s+-\s+)(\d)`)
)

func replaceFractions(text string, replace func(string) string) string {
	var out strings.Builder
	last := 0
	for _, match := range fractionRe.FindAllStringIndex(text, -1) {
		start, end := match[0], match[1]
		out.WriteString(text[last:start])
		decimalBefore := start >= 2 && (text[start-1] == '.' || text[start-1] == ',') && text[start-2] >= '0' && text[start-2] <= '9'
		decimalAfter := end+1 < len(text) && (text[end] == '.' || text[end] == ',') && text[end+1] >= '0' && text[end+1] <= '9'
		if decimalBefore || decimalAfter {
			out.WriteString(text[start:end])
		} else {
			out.WriteString(replace(text[start:end]))
		}
		last = end
	}
	out.WriteString(text[last:])
	return out.String()
}

// VerbalizeMath converts elementary math expressions (fractions, operators, decimals) into natural EN or ID speech.
func VerbalizeMath(text, locale string) string {
	out := strings.TrimSpace(text)
	words := map[string]string{"+": "plus", "-": "minus", "−": "minus", "×": "times", "*": "times", "÷": "divided by", "=": "equals"}
	if locale == "id" {
		words = map[string]string{"+": "ditambah", "-": "dikurangi", "−": "dikurangi", "×": "dikali", "*": "dikali", "÷": "dibagi", "=": "sama dengan"}
	}
	// ASCII hyphens without surrounding spaces are ambiguous with dates and ranges;
	// preserve them. Use a spaced hyphen or the minus sign for subtraction.
	// Consume adjacent operators separately, for example 3+4=7.
	for operatorRe.MatchString(out) {
		out = operatorRe.ReplaceAllStringFunc(out, func(match string) string {
			parts := operatorRe.FindStringSubmatch(match)
			return parts[1] + " " + words[strings.TrimSpace(parts[2])] + " " + parts[3]
		})
	}
	if locale == "id" {
		out = replaceFractions(out, func(m string) string {
			parts := fractionRe.FindStringSubmatch(m)
			return fmt.Sprintf("%s per %s", parts[1], parts[2])
		})
		out = decimalRe.ReplaceAllString(out, "$1 koma $2")
		replacer := strings.NewReplacer(
			" + ", " ditambah ",
			" - ", " dikurangi ",
			" × ", " dikali ",
			" * ", " dikali ",
			" ÷ ", " dibagi ",
			" = ", " sama dengan ",
			"?", " tanda tanya",
		)
		return strings.TrimSpace(replacer.Replace(out))
	}

	// English natural verbalizer
	out = replaceFractions(out, func(m string) string {
		parts := fractionRe.FindStringSubmatch(m)
		num, den := parts[1], parts[2]
		if num == "1" && den == "2" {
			return "one half"
		}
		if num == "1" && den == "4" {
			return "one quarter"
		}
		if num == "3" && den == "4" {
			return "three quarters"
		}
		if num == "1" && den == "3" {
			return "one third"
		}
		return fmt.Sprintf("%s over %s", num, den)
	})
	out = decimalRe.ReplaceAllString(out, "$1 point $2")
	replacer := strings.NewReplacer(
		" + ", " plus ",
		" - ", " minus ",
		" × ", " times ",
		" * ", " times ",
		" ÷ ", " divided by ",
		" = ", " equals ",
	)
	return strings.TrimSpace(replacer.Replace(out))
}

func (s *Service) Synthesize(text, locale string) SynthesizeResult {
	if locale != "id" {
		locale = "en"
	}
	verbalized := VerbalizeMath(text, locale)
	voiceID := "planetlogi-child-en-v1"
	if locale == "id" {
		voiceID = "planetlogi-child-id-v1"
	}

	sum := sha256.Sum256([]byte(locale + "|" + voiceID + "|" + verbalized))
	hash := hex.EncodeToString(sum[:])

	s.mu.Lock()
	defer s.mu.Unlock()
	s.totalReq++
	if cached, ok := s.cache[hash]; ok {
		s.cacheHits++
		cached.CacheHit = true
		return cached
	}

	res := SynthesizeResult{
		Hash:         hash,
		Locale:       locale,
		VoiceID:      voiceID,
		Verbalized:   verbalized,
		AudioURL:     fmt.Sprintf("%s/%s/%s.mp3", s.cdnBaseURL, locale, hash),
		CacheHit:     false,
		CacheControl: "public, max-age=31536000, immutable",
		FallbackMode: "WEB_SPEECH_API",
	}
	if len(s.cacheOrder) == maxCachedObjects {
		delete(s.cache, s.cacheOrder[0])
		s.cacheOrder = s.cacheOrder[1:]
	}
	s.cache[hash] = res
	s.cacheOrder = append(s.cacheOrder, hash)
	return res
}

func (s *Service) Metrics() CacheMetrics {
	s.mu.Lock()
	defer s.mu.Unlock()
	rate := 0.0
	if s.totalReq > 0 {
		rate = (float64(s.cacheHits) / float64(s.totalReq)) * 100.0
	}
	return CacheMetrics{
		TotalRequests: s.totalReq,
		CacheHits:     s.cacheHits,
		HitRatePct:    rate,
		CachedObjects: len(s.cache),
	}
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(_ chi.Router, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "tts-synthesize",
		Method:      http.MethodPost,
		Path:        "/api/v1/tts/synthesize",
		Summary:     "Synthesize child-friendly EN/ID neural TTS with SHA-256 CDN caching & math verbalization",
		Tags:        []string{"TTS"},
	}, func(_ context.Context, in *struct {
		Body struct {
			Text   string `json:"text" minLength:"1" maxLength:"1000"`
			Locale string `json:"locale" default:"en"`
		}
	}) (*struct {
		CacheControl string `header:"Cache-Control"`
		Body         SynthesizeResult
	}, error) {
		res := h.svc.Synthesize(in.Body.Text, in.Body.Locale)
		return &struct {
			CacheControl string `header:"Cache-Control"`
			Body         SynthesizeResult
		}{
			CacheControl: res.CacheControl,
			Body:         res,
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "tts-metrics",
		Method:      http.MethodGet,
		Path:        "/api/v1/tts/metrics",
		Summary:     "Inspect TTS CDN content-hash cache hit rate",
		Tags:        []string{"TTS"},
	}, func(_ context.Context, _ *struct{}) (*struct{ Body CacheMetrics }, error) {
		return &struct{ Body CacheMetrics }{Body: h.svc.Metrics()}, nil
	})
}
