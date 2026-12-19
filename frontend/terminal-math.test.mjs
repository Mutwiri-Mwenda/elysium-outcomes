import { test } from "node:test";
import assert from "node:assert/strict";
import {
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
