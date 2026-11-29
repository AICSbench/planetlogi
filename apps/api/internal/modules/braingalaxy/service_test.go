package braingalaxy

import (
	"context"
	"testing"
	"time"

	"github.com/AICSbench/planetlogi/apps/api/internal/platform/economy"
)

func TestBrainGalaxyNoDoubleChargeAnd25MinServerLock(t *testing.T) {
	ctx := context.Background()
	ledger := economy.NewMemoryLedger(economy.Wallet{StudentID: "stu-bg", AstroCoins: 10})
	svc := NewService(ledger)

	// 10:00 Asia/Jakarta (03:00 UTC) -> open for both school & individual
	now := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	svc.SetClockForTest(func() time.Time { return now })

	// First entry deducts 1 AC
	_, _, err := svc.EnterGame(ctx, "stu-bg", "Asia/Jakarta", "orbit-pairs", "en")
	if err != nil {
		t.Fatalf("first EnterGame failed: %v", err)
	}
	// Re-entering SAME game same day MUST NOT double-charge 1 AC!
	_, _, err = svc.EnterGame(ctx, "stu-bg", "Asia/Jakarta", "orbit-pairs", "en")
	if err != nil {
		t.Fatalf("second EnterGame failed: %v", err)
	}
	hb, err := svc.Heartbeat("stu-bg", "Asia/Jakarta", "orbit-pairs", 60)
	if err != nil || hb.UsedSec != 0 {
		t.Fatalf("client hint must not advance server time: hb=%+v err=%v", hb, err)
	}
	probe, _ := ledger.Apply(ctx, economy.MutationRequest{
		StudentID:      "stu-bg",
		Currency:       economy.CurrencyAC,
		Delta:          1,
		SourceType:     "PROBE",
		IdempotencyKey: "bg-probe-1",
	})
	if probe.Wallet.AstroCoins != 10-1+1 {
		t.Fatalf("expected exactly 1 AC deducted for repeat same-day entry, wallet=%d", probe.Wallet.AstroCoins)
	}

	// Simulate 25 minutes passing on the SERVER clock (even if client sends negative/0 hint)
	for i := 0; i < 25; i++ {
		now = now.Add(60 * time.Second)
		hb, hbErr := svc.Heartbeat("stu-bg", "Asia/Jakarta", "orbit-pairs", -999)
		if i < 24 && hbErr != nil {
			t.Fatalf("unexpected lock at minute %d: %v", i+1, hbErr)
		}
		if i == 24 && (hbErr != ErrDailyLimitReached || !hb.IsLockedByTimer || hb.RemainingSec != 0) {
			t.Fatalf("expected hard lock at 25 min, got err=%v hb=%+v", hbErr, hb)
		}
	}

	// Entering another game after 25 min MUST be rejected
	if _, _, err := svc.EnterGame(ctx, "stu-bg", "Asia/Jakarta", "comet-blitz", "en"); err != ErrDailyLimitReached {
		t.Fatalf("expected ErrDailyLimitReached, got %v", err)
	}

	// Verify school operating hours (08:00-18:00): 19:00 local time (12:00 UTC) must be closed
	svc.SetParentLimit("stu-school", ParentLimitConfig{AccountType: "SCHOOL", DailyCapMin: 20})
	svc.SetClockForTest(func() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) })
	if _, _, err := svc.EnterGame(ctx, "stu-school", "Asia/Jakarta", "orbit-pairs", "en"); err != ErrBrainGalaxyClosed {
		t.Fatalf("expected ErrBrainGalaxyClosed for school account at 19:00, got %v", err)
	}
}

func TestEntryUsesRequestedLocale(t *testing.T) {
	svc := NewService(nil)
	svc.SetClockForTest(func() time.Time { return time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC) })
	en, _, err := svc.EnterGame(context.Background(), "stu", "Asia/Jakarta", "orbit-pairs", "en")
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.EnterGame(context.Background(), "stu", "Asia/Jakarta", "orbit-pairs", "id")
	if err != nil {
		t.Fatal(err)
	}
	if en.Title == id.Title || en.Description == id.Description {
		t.Fatalf("expected localized entry metadata: en=%+v id=%+v", en, id)
	}
}

func TestHeartbeatRetainsSubsecondElapsedTime(t *testing.T) {
	svc := NewService(nil)
	now := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	svc.SetClockForTest(func() time.Time { return now })
	if _, _, err := svc.EnterGame(context.Background(), "stu", "Asia/Jakarta", "orbit-pairs", "en"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 15; i++ {
		now = now.Add(100 * time.Millisecond)
		if _, err := svc.Heartbeat("stu", "Asia/Jakarta", "orbit-pairs", 0); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(500 * time.Millisecond)
	hb, err := svc.Heartbeat("stu", "Asia/Jakarta", "orbit-pairs", 0)
	if err != nil || hb.UsedSec != 2 {
		t.Fatalf("expected 2 seconds, got %+v, %v", hb, err)
	}
}
