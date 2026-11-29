import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, createApiClient } from "./index";

const base = "https://planetlogi.example.test";
const client = createApiClient(`${base}/`);

afterEach(() => vi.unstubAllGlobals());

describe("Phase 3 API client", () => {
  it.each([
    {
      name: "bookmark a chapter whose code needs escaping",
      call: () => client.bookmarkStoryPage("planet/chapter #1", 20),
      path: "/api/v1/stories/chapters/planet%2Fchapter%20%231/bookmark",
      method: "PATCH",
      body: { page: 20 },
    },
    {
      name: "submit normalized Super Sight coordinates, including zero",
      call: () => client.tapSuperSight("sight-1", 0, 0.75, "id"),
      path: "/api/v1/super-nova/super-sight/tap?locale=id",
      method: "POST",
      body: { sessionId: "sight-1", x: 0, y: 0.75 },
    },
    {
      name: "submit indexed duel answers without changing their values",
      call: () => client.submitDuel("duel/01", { 0: { answer: "0" }, 4: { answer: "1,5" } }, "id"),
      path: "/api/v1/duels/duel%2F01/submit?locale=id",
      method: "POST",
      body: { answers: { 0: { answer: "0" }, 4: { answer: "1,5" } } },
    },
    {
      name: "recover a badge by calendar date",
      call: () => client.recoverDailyBadge("2026-11-30", "id"),
      path: "/api/v1/badges/recover?locale=id",
      method: "POST",
      body: { date: "2026-11-30" },
    },
  ])("$name", async ({ call, path, method, body }) => {
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(Response.json({}));
    vi.stubGlobal("fetch", fetchMock);

    await call();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, request] = fetchMock.mock.calls[0]!;
    expect(url).toBe(`${base}${path}`);
    expect(request).toMatchObject({ method, credentials: "include" });
    expect(JSON.parse(String(request?.body))).toEqual(body);
  });

  it("propagates insufficient funds when a story unlock is denied", async () => {
    const detail = "insufficient Astro Coins (20 AC required)";
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(Response.json({ detail }, { status: 400 }));
    vi.stubGlobal("fetch", fetchMock);

    const unlock = client.unlockStoryChapter("terra_pebble-ch1", "en");
    await expect(unlock).rejects.toBeInstanceOf(ApiError);
    await expect(unlock).rejects.toMatchObject({ status: 400, detail });
    expect(fetchMock).toHaveBeenCalledWith(
      `${base}/api/v1/stories/chapters/terra_pebble-ch1/unlock?locale=en`,
      expect.objectContaining({ method: "POST", credentials: "include" })
    );
  });

  it("sends a story bookmark as a credentialed PATCH with the chapter code in one path segment", async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(client.bookmarkStoryPage("terra/pebble?draft", 20)).resolves.toEqual({ ok: true });

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(fetchMock).toHaveBeenCalledWith(
      base + "/api/v1/stories/chapters/terra%2Fpebble%3Fdraft/bookmark",
      {
        credentials: "include",
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ page: 20 }),
      },
    );
  });

  it("does not send a client-selected opponent for random matchmaking", async () => {
    const response = { duel: { id: "duel-test", status: "IN_PROGRESS" }, energyLeft: 0 };
    const fetchMock = vi.fn().mockResolvedValue(Response.json(response));
    vi.stubGlobal("fetch", fetchMock);

    await expect(createApiClient(base).startDuel("RANDOM", undefined, "id")).resolves.toEqual(response);
    expect(fetchMock).toHaveBeenCalledWith(
      base + "/api/v1/duels/start?locale=id",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ mode: "RANDOM" }),
      }),
    );
  });

  it("preserves the server's retryable reward error on Super Warp submission", async () => {
    const detail = "reward temporarily unavailable";
    const fetchMock = vi.fn().mockResolvedValue(Response.json({ detail }, { status: 503 }));
    vi.stubGlobal("fetch", fetchMock);

    const answers = { 1: { answer: "12" }, 3: { numerator: "2", denominator: "3" } };
    await expect(createApiClient(base).finishSuperWarp("warp-test", answers, "id")).rejects.toMatchObject({
      status: 503,
      detail,
    });
    expect(fetchMock).toHaveBeenCalledOnce();
    expect(fetchMock).toHaveBeenCalledWith(
      base + "/api/v1/super-nova/super-warp/finish?locale=id",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ sessionId: "warp-test", answers }),
      }),
    );
  });
});
