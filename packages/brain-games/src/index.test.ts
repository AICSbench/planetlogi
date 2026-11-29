import { describe, expect, it } from "vitest";
import {
  BRAIN_GAME_CATALOG,
  createMemoryDeck,
  generateBalancePuzzle,
  generateFlexRound,
  generatePathfinderLevel,
  generateSpeedRound,
  isScaleBalanced,
} from "./index";

describe("brain-games 5-zone cognitive engine", () => {
  it("exposes all 5 cognitive zones with 1 AC entry cost", () => {
    expect(BRAIN_GAME_CATALOG).toHaveLength(5);
    expect(BRAIN_GAME_CATALOG.every((g) => g.entryCostAc === 1)).toBe(true);
  });

  it("creates deterministic 12-card memory deck with 6 valid pairs", () => {
    const deck = createMemoryDeck(7);
    expect(deck).toHaveLength(12);
    const pairCounts = new Map<number, number>();
    deck.forEach((c) => pairCounts.set(c.pairId, (pairCounts.get(c.pairId) ?? 0) + 1));
    expect(pairCounts.size).toBe(6);
    expect([...pairCounts.values()].every((n) => n === 2)).toBe(true);
  });

  it("generates valid flexibility, speed, balance, and pathfinder rounds", () => {
    const flex = generateFlexRound(0);
    expect(flex.rule).toBe("EVEN");
    expect(flex.expectedAccept).toBe(flex.number % 2 === 0);

    const spd = generateSpeedRound(3);
    expect(spd.leftVal).not.toBe(spd.rightVal);
    expect(spd.winner).toBe(spd.leftVal > spd.rightVal ? "left" : "right");

    const bal = generateBalancePuzzle(1);
    expect(isScaleBalanced(bal.targetWeight, [5, 10])).toBe(true);

    const path = generatePathfinderLevel(2);
    expect(path.tiles).toHaveLength(6);
    expect(path.targetSum).toBeGreaterThan(0);
  });
});
