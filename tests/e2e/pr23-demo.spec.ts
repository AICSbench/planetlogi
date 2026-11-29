import { expect, test } from "@playwright/test";

for (const locale of ["en", "id"] as const) {
  test(`billing demo does not offer payments or privacy operations (${locale})`, async ({ page }) => {
    await page.route("**/api/v1/auth/me", (route) => route.fulfill({ json: { user: {
      id: "parent-1", role: "PARENT", displayName: "Parent", preferredLocale: locale, timezone: "UTC",
    } } }));
    await page.route("**/api/v1/billing/plans**", (route) => route.fulfill({ json: { billingEnabled: false, plans: [
      { code: "GALAXY_PREMIUM_MONTHLY", name: "Premium", tagline: "Preview", priceIdr: 99000, priceUsd: 9.99, billingCycle: "MONTHLY", features: [], paymentMethods: [], recommended: false },
    ] } }));
    await page.route("**/api/v1/billing/subscription**", (route) => route.fulfill({ json: {
      accountId: "parent-1", planName: "Free", planCode: "FREE_EXPLORER", status: "FREE", currentPeriodEnd: "2027-01-01T00:00:00Z", entitlements: { allFeaturesUnlocked: true }, invoices: null,
    } }));
    await page.goto(`/${locale}/pricing`);
    await expect(page.getByText("Premium", { exact: true })).toBeVisible();
    await expect(page.getByText(locale === "id" ? /Hanya pratinjau demo/ : /Demo preview only/)).toBeVisible();
    await expect(page.getByRole("button", { name: /checkout|payment|pembayaran/i })).toHaveCount(0);
    await page.goto(`/${locale}/profile-settings/subscription`);
    await expect(page.getByText(locale === "id" ? "Belum ada kwitansi pembayaran." : "No payment receipts yet.")).toBeVisible();
    await expect(page.getByRole("button", { name: /export|ekspor|renew|perpanjangan/i })).toHaveCount(0);
  });
}
