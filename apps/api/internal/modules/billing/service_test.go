package billing

import "testing"

func TestFeatureFirstDefaultAllowAndIdempotentWebhookUpgrade(t *testing.T) {
	// Default BILLING_ENABLED=false keeps 100% of features unlocked
	svc := NewService(false)
	freeSub := svc.GetSubscription("parent-1", "en")
	if !freeSub.Entitlements.AllFeaturesUnlocked {
		t.Fatalf("expected AllFeaturesUnlocked=true when BILLING_ENABLED=false")
	}

	// Enable billing to verify entitlement gating + webhook idempotency
	svc.SetBillingEnabledForTest(true)
	gated := svc.GetSubscription("parent-1", "en")
	if gated.Entitlements.AllFeaturesUnlocked {
		t.Fatalf("expected Free Explorer gated when BILLING_ENABLED=true")
	}

	// Child account blocked by Parent Gate
	if _, err := svc.CreateCheckout("stu-1", "STUDENT", "GALAXY_PREMIUM_ANNUAL", "IDR", "QRIS"); err != ErrParentGateRequired {
		t.Fatalf("expected ErrParentGateRequired for student checkout, got %v", err)
	}

	// Parent checkout succeeds for IDR (Midtrans) and USD (Stripe)
	chkIDR, err := svc.CreateCheckout("parent-1", "PARENT", "GALAXY_PREMIUM_ANNUAL", "IDR", "QRIS")
	if err != nil || chkIDR.Provider != "MIDTRANS" {
		t.Fatalf("expected Midtrans IDR checkout, err=%v chk=%+v", err, chkIDR)
	}
	chkUSD, err := svc.CreateCheckout("parent-1", "PARENT", "GALAXY_PREMIUM_MONTHLY", "USD", "STRIPE_CARD")
	if err != nil || chkUSD.Provider != "STRIPE" {
		t.Fatalf("expected Stripe USD checkout, err=%v chk=%+v", err, chkUSD)
	}

	// First webhook upgrades entitlements immediately and issues 1 invoice
	sub1, dup1, err := svc.HandleWebhook("midtrans", "evt-1001", "parent-1", "GALAXY_PREMIUM_ANNUAL", "IDR", "QRIS", "PAYMENT_SUCCEEDED")
	if err != nil || dup1 || !sub1.Entitlements.AllFeaturesUnlocked || len(sub1.Invoices) != 1 {
		t.Fatalf("unexpected first webhook result: err=%v dup=%v sub=%+v", err, dup1, sub1)
	}

	// Webhook replay MUST be idempotent (no duplicate invoice!)
	sub2, dup2, err := svc.HandleWebhook("midtrans", "evt-1001", "parent-1", "GALAXY_PREMIUM_ANNUAL", "IDR", "QRIS", "PAYMENT_SUCCEEDED")
	if err != nil || !dup2 || len(sub2.Invoices) != 1 {
		t.Fatalf("expected idempotent webhook replay, err=%v dup=%v invoices=%d", err, dup2, len(sub2.Invoices))
	}

	// Downgrade/cancel updates status cleanly
	sub3, _, err := svc.HandleWebhook("midtrans", "evt-1002", "parent-1", "FREE_EXPLORER", "IDR", "QRIS", "SUBSCRIPTION_CANCELLED")
	if err != nil || sub3.Entitlements.AllFeaturesUnlocked {
		t.Fatalf("expected entitlements revoked on cancellation: %+v", sub3)
	}

	// Right-to-delete purges data cleanly
	erased, err := svc.EraseAccountData("parent-1", "PARENT")
	if err != nil || !erased.Purged || erased.RetainedPII != 0 {
		t.Fatalf("expected clean erasure, err=%v rec=%+v", err, erased)
	}
}
