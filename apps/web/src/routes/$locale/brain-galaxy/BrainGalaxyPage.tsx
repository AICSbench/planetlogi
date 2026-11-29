import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Clock, Lock, Trophy } from "lucide-react";
import type { Locale } from "@planetlogi/i18n";
import { ApiError, type MiniGameZone } from "@planetlogi/api-client";
import {
  createMemoryDeck,
  generateBalancePuzzle,
  generateFlexRound,
  generatePathfinderLevel,
  generateSpeedRound,
  isScaleBalanced,
  type MemoryCard,
} from "@planetlogi/brain-games";
import { GalaxyButton, GalaxyCard } from "@planetlogi/ui";
import { apiClient } from "../../../store/authStore";

function formatClock(sec: number): string {
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export function BrainGalaxyPage({ locale }: { locale: Locale }) {
  const { t } = useTranslation("brain-galaxy");
  const qc = useQueryClient();

  const [activeGame, setActiveGame] = useState<MiniGameZone | null>(null);
  const [remainingSecOverride, setRemainingSec] = useState<number | null>(null);
  const [timerLockedOverride, setTimerLocked] = useState<boolean | null>(null);
  const [score, setScore] = useState(0);
  const [scoreNotice, setScoreNotice] = useState<string | null>(null);
  const [scoreError, setScoreError] = useState(false);
  const [errorNotice, setErrorNotice] = useState<string | null>(null);
  const [closedDuringGame, setClosedDuringGame] = useState(false);
  const [pendingScore, setPendingScore] = useState<{ gameId: string; score: number } | null>(null);
  const finalHeartbeatSent = useRef(false);
  const localTimerExpired = useRef(false);
  const gameSession = useRef(0);

  // Per-game interactive state
  const [deck, setDeck] = useState<MemoryCard[]>(() => createMemoryDeck(1));
  const [flippedIds, setFlippedIds] = useState<string[]>([]);
  const [flexIdx, setFlexIdx] = useState(0);
  const [speedIdx, setSpeedIdx] = useState(0);
  const [balanceLvl, setBalanceLvl] = useState(0);
  const [chosenWeights, setChosenWeights] = useState<number[]>([]);
  const [pathLvl, setPathLvl] = useState(0);
  const [chosenTileIdxs, setChosenTileIdxs] = useState<number[]>([]);

  const hubQuery = useQuery({
    queryKey: ["brain-galaxy-hub", locale],
    queryFn: () => apiClient.getBrainGalaxyHub(locale),
  });
  const refetchHub = hubQuery.refetch;
  const lastHubDate = useRef<string | undefined>(undefined);

  useEffect(() => {
    if (!lastHubDate.current && hubQuery.data?.localDate) lastHubDate.current = hubQuery.data.localDate;
  }, [hubQuery.data?.localDate]);

  useEffect(() => {
    let cancelled = false;
    const check = async () => {
      const result = await refetchHub();
      if (!cancelled && result.isSuccess && result.data) {
        if (lastHubDate.current && lastHubDate.current !== result.data.localDate) {
          setRemainingSec(null);
          setTimerLocked(null);
        }
        lastHubDate.current = result.data.localDate;
        if (closedDuringGame && result.data.isOpen) {
          setRemainingSec(result.data.remainingSec);
          setTimerLocked(result.data.isLockedByTimer);
          setClosedDuringGame(false);
          setErrorNotice(null);
        }
      }
    };
    if (closedDuringGame) void check();
    const interval = window.setInterval(() => void check(), 60_000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [closedDuringGame, refetchHub]);

  const remainingSec = remainingSecOverride ?? hubQuery.data?.remainingSec ?? 1500;
  const timerLocked = timerLockedOverride ?? hubQuery.data?.isLockedByTimer ?? false;

  const enterMut = useMutation({
    mutationFn: (gameId: string) => apiClient.enterBrainGalaxyGame(gameId, locale),
    onSuccess: (res, gameId) => {
      gameSession.current += 1;
      const fullZone =
        hubQuery.data?.zones.find((z) => z.gameId === gameId) ?? res.zone;
      setActiveGame(fullZone);
      setRemainingSec(res.heartbeat.remainingSec);
      setTimerLocked(res.heartbeat.isLockedByTimer);
      setScore(0);
      finalHeartbeatSent.current = false;
      localTimerExpired.current = false;
      setScoreNotice(null);
      setScoreError(false);
      setErrorNotice(null);
      setDeck(createMemoryDeck(Date.now() % 100));
      setFlippedIds([]);
      setFlexIdx(0);
      setSpeedIdx(0);
      setBalanceLvl(0);
      setChosenWeights([]);
      setPathLvl(0);
      setChosenTileIdxs([]);
      void qc.invalidateQueries({ queryKey: ["brain-galaxy-hub"] });
    },
    onError: () => setErrorNotice(t("entryError")),
  });

  const heartbeatMut = useMutation({
    mutationFn: (vars: { gameId: string; elapsedSec: number; session: number }) =>
      apiClient.sendBrainGalaxyHeartbeat(vars.gameId, vars.elapsedSec),
    onSuccess: (hb, vars) => {
      if (vars.session !== gameSession.current) return;
      setErrorNotice(null);
      if (localTimerExpired.current) return;
      setRemainingSec(hb.remainingSec);
      if (hb.isLockedByTimer) {
        setTimerLocked(true);
      }
    },
    onError: (err: Error, vars) => {
      if (vars.session !== gameSession.current) return;
      if (err instanceof ApiError && err.status === 403 && err.detail === "brain galaxy is outside operating hours") {
        gameSession.current += 1;
        if (activeGame) setPendingScore({ gameId: activeGame.gameId, score });
        setActiveGame(null);
        setClosedDuringGame(true);
        setErrorNotice(t("closedDuringGame"));
      } else {
        setErrorNotice(t("heartbeatError"));
      }
    },
  });
  const sendHeartbeat = heartbeatMut.mutate;

  // A final best-effort heartbeat records the remaining server-clock time when the
  // local countdown expires before the next periodic heartbeat. It never unlocks play.
  const finalHeartbeatMut = useMutation({
    mutationFn: (gameId: string) => apiClient.sendBrainGalaxyHeartbeat(gameId, 0),
  });
  const sendFinalHeartbeat = finalHeartbeatMut.mutate;

  useEffect(() => {
    if (!activeGame || !timerLocked || remainingSecOverride !== 0 || finalHeartbeatSent.current) return;
    finalHeartbeatSent.current = true;
    sendFinalHeartbeat(activeGame.gameId);
  }, [activeGame, timerLocked, remainingSecOverride, sendFinalHeartbeat]);

  const submitScoreMut = useMutation({
    mutationFn: (submission: { gameId: string; score: number; pending: boolean }) =>
      apiClient.submitBrainGalaxyScore(submission.gameId, submission.score),
    onMutate: () => { setScoreNotice(null); setScoreError(false); },
    onSuccess: (res, submission) => {
      if (submission.pending) setPendingScore(null);
      setScoreNotice(
        res.isNewRecord
          ? t("newRecord", { best: res.bestScore })
          : t("savedScore", { best: res.bestScore })
      );
      void qc.invalidateQueries({ queryKey: ["brain-galaxy-hub"] });
    },
    onError: () => setScoreError(true),
  });

  // Live 1s HUD countdown + authoritative server heartbeat every 10s while playing
  useEffect(() => {
    if (!activeGame || timerLocked) return;
    const session = gameSession.current;
    const tick = window.setInterval(() => {
      setRemainingSec((r) => {
        const cur = r ?? 1500;
        if (cur <= 1) {
          localTimerExpired.current = true;
          setTimerLocked(true);
          return 0;
        }
        return cur - 1;
      });
    }, 1000);
    const beat = window.setInterval(() => {
      sendHeartbeat({ gameId: activeGame.gameId, elapsedSec: 10, session });
    }, 10000);
    return () => {
      window.clearInterval(tick);
      window.clearInterval(beat);
    };
  }, [activeGame, timerLocked, sendHeartbeat]);

  // Memory card tap
  function handleMemoryTap(card: MemoryCard) {
    if (timerLocked || card.matched || flippedIds.includes(card.id) || flippedIds.length >= 2) return;
    const next = [...flippedIds, card.id];
    setFlippedIds(next);
    if (next.length === 2) {
      const first = deck.find((c) => c.id === next[0]);
      const second = deck.find((c) => c.id === next[1]);
      if (first && second && first.pairId === second.pairId) {
        setDeck((d) =>
          d.map((c) => (c.pairId === first.pairId ? { ...c, matched: true } : c))
        );
        setScore((s) => s + 25);
        setFlippedIds([]);
      } else {
        window.setTimeout(() => setFlippedIds([]), 650);
      }
    }
  }

  // Active 25-min Healthy Pause Screen
  if (timerLocked && activeGame) {
    return (
      <div className="mx-auto max-w-xl">
        <GalaxyCard className="py-10 text-center space-y-4 border-amber-400/40">
          <Lock className="mx-auto h-10 w-10 text-amber-300" />
          <h1 className="text-2xl font-extrabold text-white">{t("timerExpiredTitle")}</h1>
          <p className="text-sm text-slate-300">{t("timerExpiredBody")}</p>
          {finalHeartbeatMut.isError ? (
            <div role="alert" className="space-y-2 text-sm text-rose-300">
              <p>{t("finalHeartbeatError")}</p>
              <GalaxyButton variant="secondary" onClick={() => sendFinalHeartbeat(activeGame.gameId)}>{t("retry")}</GalaxyButton>
            </div>
          ) : null}
          <GalaxyButton onClick={() => { gameSession.current += 1; setPendingScore({ gameId: activeGame.gameId, score }); setActiveGame(null); }}>{t("backToIsland")}</GalaxyButton>
        </GalaxyCard>
      </div>
    );
  }

  // Active Mini-Game Stage (All 5 Zones playable with touch & keyboard!)
  if (activeGame) {
    const flexRound = generateFlexRound(flexIdx);
    const speedRound = generateSpeedRound(speedIdx);
    const balPuzzle = generateBalancePuzzle(balanceLvl);
    const pathLevel = generatePathfinderLevel(pathLvl);
    const chosenPathSum = chosenTileIdxs.reduce((acc, idx) => acc + (pathLevel.tiles[idx] ?? 0), 0);

    return (
      <div className="mx-auto max-w-3xl space-y-5">
        {errorNotice ? (
          <div role="alert" className="rounded-xl border border-rose-400/40 bg-rose-500/15 px-4 py-3 text-sm font-semibold text-rose-200">
            {errorNotice}
          </div>
        ) : null}
        {scoreError ? <div role="alert" className="text-sm font-bold text-rose-300">{t("scoreError")}</div> : null}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <p className="text-xs font-bold uppercase tracking-wider text-cyan-300">
              {t(`zones.${activeGame.zone}`)}
            </p>
            <h1 className="text-2xl font-extrabold text-white">
              {activeGame.icon} {activeGame.title}
            </h1>
          </div>
          <div className="flex items-center gap-2">
            <span className="flex items-center gap-1.5 rounded-xl bg-amber-500/20 px-3 py-2 text-sm font-extrabold text-amber-200 planetlogi-tabular">
              <Clock className="h-4 w-4" /> {formatClock(remainingSec)}
            </span>
            <span className="rounded-xl bg-emerald-500/20 px-3 py-2 text-sm font-extrabold text-emerald-200 planetlogi-tabular">
              {t("scoreLabel")}: {score}
            </span>
          </div>
        </div>

        {/* 1. MEMORY: Orbit Pairs */}
        {activeGame.gameId === "orbit-pairs" ? (
          <GalaxyCard className="space-y-4">
            <p className="text-sm text-slate-200">{t("instructions.orbitPairs")}</p>
            <div className="grid grid-cols-3 sm:grid-cols-4 gap-3">
              {deck.map((card) => {
                const open = card.matched || flippedIds.includes(card.id);
                return (
                  <button
                    key={card.id}
                    type="button"
                    onClick={() => handleMemoryTap(card)}
                    className={`min-h-20 rounded-2xl border text-lg font-extrabold transition-all cursor-pointer ${
                      card.matched
                        ? "border-emerald-400 bg-emerald-500/25 text-emerald-100"
                        : open
                          ? "border-cyan-300 bg-[#6366F1] text-white"
                          : "border-indigo-400/30 bg-[#1E2A55] text-indigo-300 hover:bg-[#2A3A73]"
                    }`}
                  >
                    {open ? (locale === "id" ? card.label.replace(/(\d)\.(\d)/g, "$1,$2") : card.label) : "★"}
                  </button>
                );
              })}
            </div>
          </GalaxyCard>
        ) : null}

        {/* 2. FLEXIBILITY: Rule Switcher */}
        {activeGame.gameId === "rule-switcher" ? (
          <GalaxyCard className="space-y-5 text-center py-6">
            <p className="text-sm text-slate-300">{t("instructions.ruleSwitcher")}</p>
            <span className="inline-block rounded-xl bg-indigo-500/30 px-4 py-2 text-sm font-extrabold text-cyan-200">
              {flexRound.rule === "EVEN" ? t("ruleEven") : t("ruleCyan")}
            </span>
            <div className="flex justify-center">
              <div
                className={`flex h-28 w-28 items-center justify-center rounded-full text-4xl font-extrabold text-slate-950 shadow-xl ${
                  flexRound.color === "cyan" ? "bg-[#22D3EE]" : "bg-[#FBBF24]"
                }`}
              >
                {flexRound.number}
              </div>
            </div>
            <p className="text-sm font-bold text-white">{t(`meteorColor.${flexRound.color}`)}</p>
            <div className="flex justify-center gap-3">
              <GalaxyButton
                onClick={() => {
                  if (flexRound.expectedAccept) setScore((s) => s + 15);
                  setFlexIdx((i) => i + 1);
                }}
              >
                {t("yesBtn")}
              </GalaxyButton>
              <GalaxyButton
                variant="secondary"
                onClick={() => {
                  if (!flexRound.expectedAccept) setScore((s) => s + 15);
                  setFlexIdx((i) => i + 1);
                }}
              >
                {t("noBtn")}
              </GalaxyButton>
            </div>
          </GalaxyCard>
        ) : null}

        {/* 3. SPEED: Comet Blitz */}
        {activeGame.gameId === "comet-blitz" ? (
          <GalaxyCard className="space-y-5 text-center py-6">
            <p className="text-sm text-slate-300">{t("instructions.cometBlitz")}</p>
            <div className="grid grid-cols-2 gap-4">
              <button
                type="button"
                onClick={() => {
                  if (speedRound.winner === "left") setScore((s) => s + 20);
                  setSpeedIdx((i) => i + 1);
                }}
                className="min-h-28 rounded-2xl border-2 border-cyan-400/50 bg-cyan-500/15 text-2xl font-extrabold text-white hover:bg-cyan-500/30 cursor-pointer"
              >
                ☄️ {speedRound.leftExpr}
              </button>
              <button
                type="button"
                onClick={() => {
                  if (speedRound.winner === "right") setScore((s) => s + 20);
                  setSpeedIdx((i) => i + 1);
                }}
                className="min-h-28 rounded-2xl border-2 border-amber-400/50 bg-amber-500/15 text-2xl font-extrabold text-white hover:bg-amber-500/30 cursor-pointer"
              >
                ☄️ {speedRound.rightExpr}
              </button>
            </div>
          </GalaxyCard>
        ) : null}

        {/* 4. PROBLEM SOLVING: Star Balance */}
        {activeGame.gameId === "balance-scale" ? (
          <GalaxyCard className="space-y-4">
            <p className="text-sm text-slate-300">{t("instructions.balanceScale")}</p>
            <div className="flex flex-wrap items-center justify-around gap-4 rounded-2xl bg-[#0B1026] p-5">
              <div className="text-center">
                <p className="text-xs font-bold uppercase text-cyan-300">{t("targetLabel")}</p>
                <p className="text-3xl font-extrabold text-white planetlogi-tabular">
                  {balPuzzle.targetWeight} kg
                </p>
              </div>
              <span className="text-2xl">⚖️</span>
              <div className="text-center">
                <p className="text-xs font-bold uppercase text-amber-300">{t("currentSum")}</p>
                <p className="text-3xl font-extrabold text-white planetlogi-tabular">
                  {chosenWeights.reduce((a, b) => a + b, 0)} kg
                </p>
              </div>
            </div>
            <div className="flex flex-wrap gap-2">
              {balPuzzle.availableWeights.map((w) => (
                <button
                  key={w}
                  type="button"
                  onClick={() => {
                    const next = [...chosenWeights, w];
                    if (isScaleBalanced(balPuzzle.targetWeight, next)) {
                      setScore((s) => s + 30);
                      setChosenWeights([]);
                      setBalanceLvl((l) => l + 1);
                    } else {
                      setChosenWeights(next);
                    }
                  }}
                  className="min-h-12 min-w-16 rounded-xl bg-[#6366F1] px-4 text-base font-extrabold text-white hover:bg-indigo-400 cursor-pointer"
                >
                  +{w}
                </button>
              ))}
              <GalaxyButton variant="secondary" onClick={() => setChosenWeights([])}>
                {t("resetScale")}
              </GalaxyButton>
            </div>
          </GalaxyCard>
        ) : null}

        {/* 5. ADVENTURE: Star Pathfinder */}
        {activeGame.gameId === "star-pathfinder" ? (
          <GalaxyCard className="space-y-4">
            <p className="text-sm text-slate-300">{t("instructions.starPathfinder")}</p>
            <div className="flex items-center justify-between rounded-xl bg-[#0B1026] px-4 py-3 text-sm font-bold">
              <span className="text-cyan-300">
                {t("targetLabel")}: {pathLevel.targetSum}
              </span>
              <span className="text-amber-300">
                {t("currentSum")}: {chosenPathSum} ({chosenTileIdxs.length}/3)
              </span>
            </div>
            <div className="grid grid-cols-3 gap-3">
              {pathLevel.tiles.map((val, idx) => {
                const selected = chosenTileIdxs.includes(idx);
                return (
                  <button
                    key={idx}
                    type="button"
                    onClick={() => {
                      const next = selected
                        ? chosenTileIdxs.filter((i) => i !== idx)
                        : chosenTileIdxs.length < 3
                          ? [...chosenTileIdxs, idx]
                          : chosenTileIdxs;
                      const sum = next.reduce((acc, i) => acc + (pathLevel.tiles[i] ?? 0), 0);
                      if (next.length === 3 && sum === pathLevel.targetSum) {
                        setScore((s) => s + 35);
                        setChosenTileIdxs([]);
                        setPathLvl((l) => l + 1);
                      } else {
                        setChosenTileIdxs(next);
                      }
                    }}
                    className={`min-h-16 rounded-2xl border text-xl font-extrabold cursor-pointer ${
                      selected
                        ? "border-pink-400 bg-pink-500/35 text-white"
                        : "border-indigo-400/30 bg-[#1E2A55] text-slate-100"
                    }`}
                  >
                    🚀 {val}
                  </button>
                );
              })}
            </div>
          </GalaxyCard>
        ) : null}

        {scoreNotice ? (
          <div className="rounded-xl bg-emerald-500/20 px-4 py-2.5 text-sm font-bold text-emerald-200">
            {scoreNotice}
          </div>
        ) : null}

        <div className="flex flex-wrap justify-between gap-2">
          <GalaxyButton variant="secondary" onClick={() => { gameSession.current += 1; setActiveGame(null); }}>
            {t("backToIsland")}
          </GalaxyButton>
          <GalaxyButton onClick={() => submitScoreMut.mutate({ gameId: activeGame.gameId, score, pending: false })} disabled={submitScoreMut.isPending}>
            <Trophy className="h-4 w-4 mr-1.5" /> {t("submitScore")}
          </GalaxyButton>
        </div>
      </div>
    );
  }

  // Galaxy Island Hub Map (5 Zones)
  const hub = hubQuery.data;
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold text-white">{t("title")}</h1>
          <p className="mt-1 text-sm text-slate-300">{t("subtitle")}</p>
          {!closedDuringGame ? <p className="mt-1 text-xs text-cyan-300">{hub?.windowNotice}</p> : null}
        </div>
        <GalaxyCard className="flex items-center gap-3 px-5 py-3 border-emerald-400/35">
          <Clock className="h-6 w-6 text-emerald-300" />
          <div>
            <p className="text-xs font-semibold text-slate-300">{t("timerLabel")}</p>
            <p className="text-2xl font-extrabold text-white planetlogi-tabular">
              {formatClock(remainingSec)}
            </p>
          </div>
        </GalaxyCard>
      </div>

      {errorNotice ? (
        <div role="alert" className="rounded-xl border border-rose-400/40 bg-rose-500/15 px-4 py-3 text-sm font-semibold text-rose-200">
          {errorNotice}
        </div>
      ) : null}
      {hubQuery.isError ? (
        <div role="alert" className="text-sm text-rose-300">
          {t("hubError")} <button type="button" className="underline" onClick={() => void hubQuery.refetch()}>{t("retry")}</button>
        </div>
      ) : null}
      {timerLocked ? <p className="text-sm font-bold text-amber-200">{t("timerExpiredTitle")}</p> : null}
      {finalHeartbeatMut.isPending ? <p role="status" className="text-sm text-amber-200">{t("finalHeartbeatPending")}</p> : null}
      {finalHeartbeatMut.isError && finalHeartbeatMut.variables ? (
        <div role="alert" className="space-y-2 text-sm text-rose-300">
          <p>{t("finalHeartbeatError")}</p>
          <GalaxyButton variant="secondary" onClick={() => { if (finalHeartbeatMut.variables) sendFinalHeartbeat(finalHeartbeatMut.variables); }}>{t("retry")}</GalaxyButton>
        </div>
      ) : null}
      {scoreError ? <p role="alert" className="text-sm font-bold text-rose-300">{t("scoreError")}</p> : null}
      {scoreNotice ? <p className="text-sm font-bold text-emerald-300">{scoreNotice}</p> : null}
      {pendingScore ? (
        <GalaxyCard className="space-y-3">
          <p className="text-sm text-white">{t("pendingScore", { score: pendingScore.score })}</p>
          <div className="flex flex-wrap gap-2">
            <GalaxyButton disabled={submitScoreMut.isPending} onClick={() => submitScoreMut.mutate({ ...pendingScore, pending: true })}>{t("submitScore")}</GalaxyButton>
            <GalaxyButton variant="secondary" disabled={submitScoreMut.isPending} onClick={() => { if (window.confirm(t("discardScoreConfirm"))) { setPendingScore(null); setScoreError(false); } }}>{t("discardScore")}</GalaxyButton>
          </div>
        </GalaxyCard>
      ) : null}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {(hub?.zones ?? []).map((z) => (
          <GalaxyCard key={z.gameId} className="flex flex-col justify-between space-y-4">
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span
                  className="rounded-lg px-2.5 py-1 text-xs font-extrabold text-slate-950"
                  style={{ backgroundColor: z.accentColor }}
                >
                  {t(`zones.${z.zone}`)}
                </span>
                <span className="text-xs font-bold text-amber-200">
                  {z.unlockedToday ? t("unlockedToday") : t("entryCost")}
                </span>
              </div>
              <h2 className="text-xl font-extrabold text-white">
                {z.icon} {z.title}
              </h2>
              <p className="text-sm text-slate-300">{z.description}</p>
              <p className="text-xs font-semibold text-cyan-300">
                {t("bestScore", { score: z.bestScore })}
              </p>
            </div>
            <GalaxyButton
              onClick={() => enterMut.mutate(z.gameId)}
              disabled={enterMut.isPending || closedDuringGame || timerLocked || Boolean(pendingScore) || finalHeartbeatMut.isPending || finalHeartbeatMut.isError || hub?.isOpen === false}
            >
              {t("playButton")}
            </GalaxyButton>
          </GalaxyCard>
        ))}
      </div>
    </div>
  );
}
