import { test } from "node:test";
import assert from "node:assert/strict";
import { parseHistory, mergeQuotes } from "./src/lib/quote-history.ts";
const point = (time, midpoint = "0.5") => ({
  network: "testnet",
  encoding: "10",
  coin: "#10",
  time: String(time),
  receivedAt: "2026-12-18T08:00:00Z",
  midpoint,
  bidDepth: "9007199254740993",
  askDepth: "2",
  bookState: "two-sided",
});
const history = () => ({
  network: "testnet",
  outcome: "1",
  side: "0",
  encoding: "10",
  coin: "#10",
  kind: "kataret_recorded",
  status: "partial",
  partial: true,
  range: "1h",
  interval: "5000",
  points: [point(1000)],
  coverageStart: "1000",
  coverageEnd: "1000",
  recordingError: null,
});
test("history isolates network, identity and chronology", () => {
  assert.equal(
    parseHistory(history(), "testnet", "1", 0).points[0].bidDepth,
    "9007199254740993",
  );
  for (const mutate of [
    (h) => (h.network = "mainnet"),
    (h) => (h.coin = "#11"),
    (h) => h.points.push(point(1000)),
    (h) => h.points.push(point(500)),
    (h) => (h.points[0].network = "mainnet"),
    (h) => (h.points[0].bookState = "one-sided"),
  ]) {
    const h = history();
    mutate(h);
    assert.throws(() => parseHistory(h, "testnet", "1", 0));
  }
});
test("delayed history cannot replace a newer stream and memory is bounded", () => {
  const merged = mergeQuotes(
    [point(1000, "0.4"), point(3000, "0.6")],
    [point(1000, "0.5"), point(2000, "0.55")],
    0,
    4000,
  );
  assert.deepEqual(
    merged.map((p) => p.time),
    ["1000", "2000", "3000"],
  );
  assert.equal(merged[0].midpoint, "0.5");
  assert.equal(
    mergeQuotes(
      Array.from({ length: 3000 }, (_, i) => point(i + 1)),
      [],
      0,
      4000,
    ).length,
    2048,
  );
});
test("native trade candles remain distinct from quote midpoints", () => {
  const h = history();
  h.native = {
    status: "available",
    observedAt: "2026-12-18T08:00:00Z",
    candles: [
      {
        time: "1000",
        endTime: "59999",
        coin: "#10",
        interval: "1m",
        open: "0.4",
        close: "0.6",
        high: "0.6",
        low: "0.4",
        volume: "9007199254740993",
        trades: "18446744073709551615",
      },
    ],
  };
  h.preferredSource = "hyperliquid_native";
  const parsed = parseHistory(h, "testnet", "1", 0);
  assert.equal(parsed.points[0].midpoint, "0.5");
  assert.equal(parsed.native.candles[0].close, "0.6");
  assert.equal(parsed.native.candles[0].trades, "18446744073709551615");
  h.native.candles[0].coin = "#11";
  assert.throws(() => parseHistory(h, "testnet", "1", 0));
});

test("live updates replace only the current sampled interval", () => {
  const p = mergeQuotes(
    [point(1000, "0.4"), point(6000, "0.5")],
    [point(9000, "0.6"), point(7000, "0.55")],
    0,
    10000,
    5000,
  );
  assert.deepEqual(
    p.map((p) => p.time),
    ["1000", "9000"],
  );
  assert.equal(p[1].midpoint, "0.6");
});
