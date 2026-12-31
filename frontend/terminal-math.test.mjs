import { test } from "node:test";
import assert from "node:assert/strict";
import {
  priceAlert,
  riskSize,
  outcomeUnits,
  thresholdMove,
  estimateFill,
  midpointWarning,
  bookAnalytics,
  quantityFromQuote,
  decimalProduct,
  decimalAdd,
  basisPoints,
} from "./src/lib/terminal-math.ts";
const level = (price, quantity) => ({ price, quantity, orders: "1" });
const book = {
  coin: "#10",
  time: "1797577988660",
  bids: [level("0.3", "10"), level("0.4", "2")],
  asks: [level("0.6", "2"), level("0.5", "3")],
};
test("exact cumulative depth and unsorted input", () => {
  const a = bookAnalytics(book);
  assert.equal(a.asks[0].price, "0.5");
  assert.equal(a.asks[1].cumulativeQuantity, "5");
  assert.equal(a.askNotional, "2.7");
  assert.equal(a.bidNotional, "3.8");
  assert.equal(a.imbalance, "41.1765");
});
test("buy VWAP, exact notional and slippage", () => {
  const f = estimateFill(book, "buy", "4");
  assert.equal(f.notional, "2.1");
  assert.equal(f.vwap, "0.525");
  assert.equal(f.slippageBps, "500");
  assert.equal(f.unfilled, "0");
});
test("partial fills never extrapolate liquidity", () => {
  const f = estimateFill(book, "buy", "10");
  assert.equal(f.filled, "5");
  assert.equal(f.unfilled, "5");
  assert.equal(f.notional, "2.7");
  assert.equal(f.partial, true);
});
test("limit and sell semantics", () => {
  assert.equal(estimateFill(book, "buy", "10", "0.5").filled, "3");
  const f = estimateFill(book, "sell", "4");
  assert.equal(f.notional, "1.4");
  assert.equal(f.vwap, "0.35");
  assert.equal(f.slippageBps, "1250");
  assert.equal(estimateFill(book, "sell", "4", "0.4").filled, "2");
});
test("exact quantities exceed JS safe integer", () => {
  assert.equal(
    decimalAdd("9007199254740993", "0.000000000000000001"),
    "9007199254740993.000000000000000001",
  );
  assert.equal(
    decimalProduct("0.100000000000000001", "9007199254740993"),
    "900719925474099.309007199254740993",
  );
  assert.equal(quantityFromQuote("100", "0.4"), "250");
  assert.equal(quantityFromQuote("1", "0.3"), "3.333333333333333333");
  assert.equal(basisPoints("0.000123"), "1.23");
});
test("empty, one-sided, crossed and invalid books", () => {
  assert.equal(estimateFill({ ...book, asks: [] }, "buy", "1").filled, "0");
  assert.equal(
    estimateFill({ ...book, bids: [], asks: [] }, "buy", "1").unfilled,
    "1",
  );
  assert.equal(
    estimateFill({ ...book, bids: [level("0.8", "2")] }, "buy", "1"),
    null,
  );
  assert.equal(estimateFill(book, "buy", "-1"), null);
  assert.equal(estimateFill(book, "buy", "0"), null);
  assert.equal(quantityFromQuote("1", "0"), null);
});
test("half spread and book walking are separate costs for the filled quantity", () => {
  const top = estimateFill(book, "buy", "2");
  assert.equal(top.spreadCost, "0.1");
  assert.equal(top.slippageBps, "0");
  const walk = estimateFill(book, "buy", "4");
  assert.equal(walk.spreadCost, "0.2");
  assert.equal(walk.slippageBps, "500");
  assert.equal(estimateFill(book, "sell", "10", "0.4").spreadCost, "0.1");
  assert.equal(
    estimateFill({ ...book, bids: [] }, "buy", "2").spreadCost,
    undefined,
  );
  assert.equal(estimateFill(book, "buy", "2", "0.2").spreadCost, undefined);
});
test("wide and stale midpoint warnings use exact boundaries", () => {
  const b = {
    bookState: "two-sided",
    midpoint: "0.5",
    spread: "0.099999999999999999",
  };
  assert.equal(midpointWarning(b, true), undefined);
  assert.match(midpointWarning(b, false), /stale/);
  assert.match(
    midpointWarning({ ...b, spread: "0.10" }, true),
    /10 percentage points/,
  );
});

test("underlying movement uses signed exact USD distances and half-even percent rounding", () => {
  assert.deepEqual(thresholdMove("3", "2"), {
    distance: "1",
    delta: "-1",
    percent: "-33.33333333",
  });
  assert.deepEqual(thresholdMove("0.1", "0.12"), {
    distance: "0.02",
    delta: "0.02",
    percent: "20",
  });
  assert.equal(
    thresholdMove("9007199254740993.01", "9007199254740993.02").delta,
    "0.01",
  );
  assert.equal(thresholdMove("1", "1.00000000005").percent, "0");
  assert.equal(thresholdMove("0", "1"), undefined);
});

import {
  combine,
  compact,
  money,
  unsupported,
  geckoDays,
  nativeSeconds,
} from "./src/lib/pulse.ts";
test("exact compact USD and percentage presentation", () => {
  assert.equal(compact("999999999.99"), "1B");
  assert.equal(compact("1234567890123.987"), "1.23T");
  assert.equal(compact("-0.00000001", false), "−<0.01");
  assert.equal(money("9007199254740993.125"), "$9,007,199,254,740,993.13");
  assert.equal(money("0.001278"), "$0.001278");
});
test("native chart capability boundaries", () => {
  for (const feed of ["coingecko", "hyperliquid-perp"]) {
    for (const interval of ["1s", "5s", "10s", "15s", "30s"])
      assert.ok(unsupported(feed, interval, "1H"));
    assert.ok(unsupported(feed, "1D", "ALL"));
  }
  assert.ok(unsupported("coingecko", "30m", "7D"));
  assert.equal(geckoDays("4h", "15D"), 30);
  assert.equal(nativeSeconds("coingecko", "6h"), 1800);
  assert.equal(geckoDays("1h", "1D"), 1);
  assert.ok(unsupported("coingecko", "6h", "7D"));
  assert.equal(nativeSeconds("hyperliquid-perp", "6h"), 3600);
  assert.ok(unsupported("hyperliquid-perp", "1m", "7D"));
  assert.equal(unsupported("hyperliquid-perp", "10m", "15D"), "");
  assert.equal(unsupported("hyperliquid-perp", "4h", "1Y"), "");
});
test("rollups preserve exact extrema and reject incomplete, open or misaligned groups", () => {
  const a = {
    time: 0,
    open: "2",
    high: "9007199254740993.00001",
    low: "1.25",
    close: "9",
  };
  const b = {
    time: 5,
    open: "9",
    high: "9007199254740993.00002",
    low: "1.249",
    close: "10",
  };
  assert.deepEqual(combine([a, b], 5, 10, 10), [
    { ...a, high: b.high, low: b.low, close: b.close },
  ]);
  assert.deepEqual(combine([a, b], 5, 10, 9), []);
  assert.deepEqual(combine([a, { ...b, time: 10 }], 5, 10, 20), []);
  assert.deepEqual(combine([b, { ...b, time: 10 }], 5, 10, 20), []);
  assert.throws(() => combine([a, b], 5, 7, 20));
});

test("whole-share budget, depth impact and alpha unit limits", () => {
  assert.deepEqual(riskSize("100", "2.5", "0.3"), {
    budget: "2.5",
    shares: "8",
  });
  assert.equal(riskSize("100", "101", "0.3"), undefined);
  assert.equal(outcomeUnits("mainnet", "1", "2"), undefined);
  assert.equal(
    outcomeUnits("testnet", "1", "184467440737"),
    "18446744073700000000",
  );
  assert.equal(outcomeUnits("testnet", "1", "184467440738"), undefined);
  assert.equal(outcomeUnits("testnet", "1", "0.5"), undefined);
  const fill = estimateFill(book, "buy", "4", "0.6");
  assert.equal(fill.levelsUsed, 2);
  assert.equal(fill.worstPrice, "0.6");
  assert.equal(fill.impactCost, "0.1");
  assert.equal(estimateFill(book, "sell", "4", "0.3").impactCost, "0.2");
});
test("local threshold requires a fresh consistent live two-sided book", () => {
  const b = {
    ...book,
    bookState: "two-sided",
    bestBid: "0.4",
    bestAsk: "0.5",
    midpoint: "0.45",
  };
  const now = Number(b.time);
  assert.equal(priceAlert(b, "0.45", true, true, now), "Threshold reached");
  assert.equal(
    priceAlert(b, "0.449999999999999999", false, true, now),
    "Monitoring",
  );
  assert.equal(priceAlert(b, "0.45", true, false, now), "Alert paused");
  for (const offset of [-1, 15001])
    assert.equal(
      priceAlert(b, "0.45", true, true, now + offset),
      "Alert paused",
    );
  assert.equal(
    priceAlert({ ...b, midpoint: "0.6" }, "0.45", true, true, now),
    "Alert paused",
  );
});
