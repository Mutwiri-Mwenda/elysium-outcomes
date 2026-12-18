import { test } from "node:test";
import assert from "node:assert/strict";
import { parseMarketEvent, probability } from "./src/lib/market-stream.ts";
const event = () => ({
  network: "testnet",
  outcome: "11074",
  side: "1",
  encoding: "110741",
  coin: "#110741",
  state: "live",
  connected: true,
  fresh: true,
  connectionGeneration: "1",
  interestGeneration: "2",
  receivedAt: new Date().toISOString(),
  mode: "upstream",
  provenance: {
    provider: "hyperliquid",
    kind: "websocket_observation",
    sourceTimestamp: "1797514930932",
  },
  data: {
    coin: "#110741",
    time: "1797514930932",
    bids: [],
    asks: [
      {
        price: "0.4700000000000000000000001",
        quantity: "9007199254740993",
        orders: "18446744073709551615",
      },
    ],
  },
});
test("stream keeps decimal and uint64 text exact", () => {
  const e = event();
  assert.deepEqual(
    parseMarketEvent(JSON.stringify(e), "testnet", "11074", 1),
    e,
  );
});
test("network, side, coin and encoding mismatches are rejected", () => {
  for (const [key, value] of [
    ["network", "mainnet"],
    ["side", "0"],
    ["encoding", "110740"],
    ["coin", "#110740"],
    ["outcome", "11075"],
  ]) {
    const e = event();
    e[key] = value;
    assert.throws(() =>
      parseMarketEvent(JSON.stringify(e), "testnet", "11074", 1),
    );
  }
});
test("invalid live attribution and oversized book rejected", () => {
  for (const mutate of [
    (e) => (e.mode = "fixture"),
    (e) => (e.connected = false),
    (e) => (e.fresh = false),
    (e) => (e.provenance.kind = "historical_fixture"),
    (e) => (e.provenance.sourceTimestamp = "1"),
    (e) => (e.data = null),
    (e) => (e.receivedAt = null),
    (e) => (e.data.asks[0].price = 0.47),
    (e) => (e.data.asks = Array(201).fill(e.data.asks[0])),
  ]) {
    const e = event();
    mutate(e);
    assert.throws(() =>
      parseMarketEvent(JSON.stringify(e), "testnet", "11074", 1),
    );
  }
});
test("probability uses exact decimal arithmetic", () => {
  assert.equal(probability("0.548685"), "54.8685%");
  assert.equal(
    probability("0.0000000000000000000000001"),
    "0.00000000000000000000001%",
  );
  assert.equal(probability("1.000"), "100%");
  assert.equal(probability("0"), "0%");
  assert.equal(probability("1.1"), undefined);
});

test("receipt timestamps accept explicit UTC offsets", () => {
  const e = event();
  e.receivedAt = "2026-12-18T12:00:00.123456789+03:00";
  assert.equal(
    parseMarketEvent(JSON.stringify(e), "testnet", "11074", 1).receivedAt,
    e.receivedAt,
  );
});
