import { expect, test } from "@playwright/test";

test("session network failure offers a retry without bypassing the role gate", async ({ page }) => {
  let attempts = 0;
  await page.route("**/api/v1/auth/me", (route) => {
    attempts++;
    if (attempts <= 2) return route.abort();
    return route.fulfill({ json: { user: { id: "teacher-1", role: "TEACHER", displayName: "Teacher", preferredLocale: "en", timezone: "UTC" } } });
  });
  await page.goto("/en/teacher");
  await expect(page.getByRole("alert").filter({ hasText: "Could not check your session" })).toBeVisible();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("combobox").first()).toBeVisible();
  await expect(page).toHaveURL(/\/en\/teacher$/);
});

test("role gates wait for the session and redirect unauthorized users", async ({ page }) => {
  await page.route("**/api/v1/auth/me", (route) => route.fulfill({ json: { user: {
    id: "student", role: "STUDENT", displayName: "Pilot", preferredLocale: "en", timezone: "UTC",
  } } }));
  await page.goto("/en/admin");
  await expect(page).toHaveURL(/\/en\/dashboard$/);
  await page.goto("/en/teacher");
  await expect(page).toHaveURL(/\/en\/dashboard$/);
});

test("authorized teacher can open the teacher portal", async ({ page }) => {
  await page.route("**/api/v1/auth/me", (route) => route.fulfill({ json: { user: {
    id: "teacher-1", role: "TEACHER", displayName: "Teacher", preferredLocale: "en", timezone: "UTC",
  } } }));
  await page.goto("/en/teacher");
  await expect(page).toHaveURL(/\/en\/teacher$/);
  await expect(page.getByRole("combobox").first()).toBeVisible();
});

test("timer expiry preserves the unsaved score for retry", async ({ page }) => {
  const zone = { gameId: "rule-switcher", zone: "FLEXIBILITY", title: "Rule Switcher", description: "", icon: "", accentColor: "cyan", entryCostAc: 1, unlockedToday: true, bestScore: 0 };
  await page.route("**/api/v1/auth/me", (route) => route.fulfill({ json: { user: {
    id: "student", role: "STUDENT", displayName: "Pilot", preferredLocale: "en", timezone: "UTC",
  } } }));
  await page.route("**/api/v1/brain-galaxy/hub**", (route) => route.fulfill({ json: {
    localDate: "2026-11-29", isOpen: true, windowNotice: "", accountType: "INDIVIDUAL", dailyCapSec: 1500, usedSec: 1497, remainingSec: 3, isLockedByTimer: false, zones: [zone],
  } }));
  await page.route("**/api/v1/brain-galaxy/games/rule-switcher/enter**", (route) => route.fulfill({ json: {
    zone, heartbeat: { usedSec: 1497, remainingSec: 3, isLockedByTimer: false },
  } }));
  let heartbeats = 0;
  let releaseFirst!: () => void;
  const firstPending = new Promise<void>((resolve) => { releaseFirst = resolve; });
  await page.route("**/api/v1/brain-galaxy/heartbeat", async (route) => {
    heartbeats++;
    expect(route.request().postDataJSON()).toEqual({ gameId: "rule-switcher", elapsedSec: 0 });
    if (heartbeats === 1) { await firstPending; return route.abort(); }
    return route.fulfill({ json: { usedSec: 1500, remainingSec: 0, isLockedByTimer: true } });
  });
  let submitted: unknown;
  await page.route("**/api/v1/brain-galaxy/games/rule-switcher/score", (route) => {
    submitted = route.request().postDataJSON();
    return route.fulfill({ json: { gameId: "rule-switcher", score: 15, bestScore: 15, isNewRecord: true, remainingSec: 0 } });
  });
  await page.goto("/en/brain-galaxy");
  await page.getByRole("button", { name: "Launch Mini-Game" }).click();
  await page.getByRole("button", { name: "YES (Match)" }).click();
  await expect(page.getByText("25-Minute Healthy Play Complete!")).toBeVisible();
  await page.getByRole("button", { name: "Back to Galaxy Island" }).click();
  await expect(page.getByText("Syncing your play time…")).toBeVisible();
  releaseFirst();
  await expect(page.getByRole("alert").filter({ hasText: "couldn't sync your play time" })).toBeVisible();
  expect(heartbeats).toBe(1);
  await page.getByRole("button", { name: "Retry" }).click();
  await expect.poll(() => heartbeats).toBe(2);
  await expect(page.getByRole("alert").filter({ hasText: "couldn't sync your play time" })).toHaveCount(0);
  await expect(page.getByText("25-Minute Healthy Play Complete!")).toBeVisible();
  await expect(page.getByText(/Your score of 15 has not been saved/)).toBeVisible();
  await page.getByRole("button", { name: "Save High Score" }).click();
  await expect.poll(() => submitted).toEqual({ score: 15 });
});

for (const staleStatus of [200, 403]) {
  test(`late periodic heartbeat ${staleStatus} cannot change a new game`, async ({ page }) => {
    const zone = { gameId: "rule-switcher", zone: "FLEXIBILITY", title: "Rule Switcher", description: "", icon: "", accentColor: "cyan", entryCostAc: 1, unlockedToday: true, bestScore: 0 };
    await page.addInitScript(() => {
      const original = window.setInterval;
      window.setInterval = ((handler: TimerHandler, timeout?: number, ...args: unknown[]) => original(handler, timeout === 10000 ? 300 : timeout, ...args)) as typeof window.setInterval;
    });
    await page.route("**/api/v1/auth/me", (route) => route.fulfill({ json: { user: {
      id: "student", role: "STUDENT", displayName: "Pilot", preferredLocale: "en", timezone: "UTC",
    } } }));
    await page.route("**/api/v1/brain-galaxy/hub**", (route) => route.fulfill({ json: {
      localDate: "2026-11-29", isOpen: true, windowNotice: "", accountType: "INDIVIDUAL", dailyCapSec: 1500, usedSec: 0, remainingSec: 1500, isLockedByTimer: false, zones: [zone],
    } }));
    await page.route("**/api/v1/brain-galaxy/games/rule-switcher/enter**", (route) => route.fulfill({ json: {
      zone, heartbeat: { usedSec: 0, remainingSec: 1500, isLockedByTimer: false },
    } }));
    let release!: () => void;
    let observed = false;
    const held = new Promise<void>((resolve) => { release = resolve; });
    await page.route("**/api/v1/brain-galaxy/heartbeat", async (route) => {
      if (!observed) {
        observed = true;
        await held;
        return staleStatus === 200
          ? route.fulfill({ json: { usedSec: 1500, remainingSec: 0, isLockedByTimer: true } })
          : route.fulfill({ status: 403, json: { detail: "brain galaxy is outside operating hours" } });
      }
      return route.fulfill({ json: { usedSec: 0, remainingSec: 1500, isLockedByTimer: false } });
    });
    await page.goto("/en/brain-galaxy");
    await page.getByRole("button", { name: "Launch Mini-Game" }).click();
    await expect.poll(() => observed).toBe(true);
    await page.getByRole("button", { name: "Back to Galaxy Island" }).click();
    await page.getByRole("button", { name: "Launch Mini-Game" }).click();
    await expect(page.getByRole("button", { name: "YES (Match)" })).toBeVisible();
    release();
    await page.waitForTimeout(500);
    await expect(page.getByRole("button", { name: "YES (Match)" })).toBeVisible();
    await expect(page.getByText("25-Minute Healthy Play Complete!")).toHaveCount(0);
    await expect(page.getByText("Brain Galaxy is closed now.", { exact: false })).toHaveCount(0);
  });
}
