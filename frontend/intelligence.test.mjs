import { test } from "node:test";
import assert from "node:assert/strict";
import { marketSchema, settlementSchema } from "./src/lib/api.ts";
import {
  compareOptional,
  filterMarkets,
  sortMarkets,
  groupMarkets,
  marketLink,
  rowUsable,
  discoverySide,
  movementPP,
  getIntelligence,
} from "./src/lib/intelligence.ts";
const market = (id, extra = {}) =>
  marketSchema.parse({
    id,
    name: "template:binaryPrice",
    description: "perp:BTC|threshold:" + id,
    sides: ["template:Yes", "template:No"],
    category: "Crypto",
    groups: [],
    quote: "USDC",
    ...extra,
  });
const row = (m, metrics = {}, extra = {}) => ({
  market: m,
  side: "0",
  network: "mainnet",
  encoding: m.id + "0",
  fresh: true,
  state: "fresh",
  latest: {
    time: String(Date.now()),
    receivedAt: new Date().toISOString(),
    metrics,
    book: null,
  },
  history: [],
  ...extra,
});
test("missing financial values sort last in both directions; exact large values", () => {
  for (const desc of [false, true]) {
    assert.equal(compareOptional(undefined, "0", desc), 1);
    assert.equal(compareOptional("0", undefined, desc), -1);
  }
  assert.equal(compareOptional("9007199254740993", "9007199254740992"), 1);
  const a = market("1"),
    b = market("2");
  assert.equal(
    sortMarkets([a, b], [row(b, { bidNotional: "1" })], "depth")[0].id,
    "2",
  );
});
test("search and category/lifecycle filtering preserve unknown states", () => {
  const a = market("1"),
    b = market("2", { category: "Sports" });
  assert.equal(filterMarkets([a, b], [], "BTC", "Crypto", "unknown").length, 1);
  assert.equal(
    filterMarkets([a], [], "", "All markets", "observed-active").length,
    0,
  );
  assert.equal(
    filterMarkets([a], [row(a)], "", "All markets", "observed-active").length,
    1,
  );
  assert.equal(
    filterMarkets([a], [], "", "All markets", "reported-settled").length,
    0,
  );
});
test("group only actual question ids, preserve full relationships and labels", () => {
  const q = { id: "7", name: "Question", description: "" };
  const a = market("1", { questions: [q], groups: ["Question · 7"] }),
    b = market("2", { questions: [q], groups: ["Question · 7"] }),
    c = market("3", { groups: ["unverified prose group"] });
  const g = groupMarkets([a, b, c]);
  assert.deepEqual(
    g.groups[0].markets.map((m) => m.id),
    ["1", "2"],
  );
  assert.equal(g.singles[0].id, "3");
  assert.equal(groupMarkets([a]).singles.length, 1);
});
test("outcome links are exact and drafts have no price or size", () => {
  assert.equal(
    marketLink(market("123"), "testnet", 1, true),
    "/markets/123?network=testnet&side=1#trade-ticket",
  );
  const m = market("1", {
    name: "template:sportsContestWinner",
    sides: ["template:{shortNameA}", "template:{shortNameB}"],
    description: "shortNameA:ABC|shortNameB:DEF",
  });
  assert.equal(discoverySide(m, 1), "DEF");
  assert.equal(m.sides[1], "template:{shortNameB}");
  assert.equal(movementPP("0.500000000000000001", "0.5"), "0.0000000000000001");
});
test("freshness checks source and receipt, one-sided values never inferred", () => {
  const r = row(market("1"));
  assert.equal(rowUsable(r), true);
  r.latest.time = String(Date.now() - 16000);
  assert.equal(rowUsable(r), false);
  r.latest.time = String(Date.now());
  r.latest.receivedAt = new Date(Date.now() - 16000).toISOString();
  assert.equal(rowUsable(r), false);
});
test("intelligence API rejects crossed network responses", async () => {
  const saved = global.fetch;
  global.fetch = async () => ({
    ok: true,
    json: async () => ({ network: "testnet", mode: "fixture", data: {} }),
  });
  try {
    await assert.rejects(getIntelligence("mainnet"));
  } finally {
    global.fetch = saved;
  }
});

test("settlement reports preserve missing payouts and exact zero", () => {
  const direct = {
    id: "1",
    name: "Example",
    description: "",
    authentication: "HTTP observation",
    details: "",
    fraction: "1.0",
    complement: "0.0",
  };
  assert.deepEqual(settlementSchema.parse(direct), direct);
  const native = {
    id: "20114",
    authentication: "Sequencer-attested",
    details: "Settled",
  };
  const unavailable = { ...native, status: 3 };
  assert.deepEqual(settlementSchema.parse(unavailable), unavailable);
  assert.equal(
    settlementSchema.safeParse({ ...direct, ...unavailable }).success,
    false,
  );
  const zero = {
    ...native,
    status: 2,
    fraction: "0.00000000",
    complement: "1",
  };
  assert.deepEqual(settlementSchema.parse(zero), zero);
});

import {
  available,
  valuePosition,
  verifiedPnL,
  groups,
  scenario,
  fresh,
} from "./src/lib/portfolio.ts";
const holding = { coin: "+14750", total: "10", hold: "2", entryNotional: "3" };
const level = (price, quantity) => ({ price, quantity, orders: "1" });
test("Track P marks never substitute for limited exit depth", () => {
  const book = {
    coin: "#14750",
    time: "1",
    bids: [level("0.2", "1"), level("0.4", "2")],
    asks: [level("0.6", "3")],
  };
  const v = valuePosition(holding, book);
  assert.equal(v.mark, "5");
  assert.equal(v.exit.notional, "1");
  assert.equal(v.exit.unfilled, "5");
  assert.equal(valuePosition(holding, { ...book, coin: "#14751" }), undefined);
  assert.equal(
    valuePosition(holding, { ...book, asks: [level("0.1", "1")] }),
    undefined,
  );
  assert.equal(valuePosition(holding, { ...book, asks: [] }).mark, undefined);
  assert.equal(available({ ...holding, hold: "11" }), undefined);
  assert.equal(
    available({ ...holding, total: "9007199254740993.00001" }),
    "9007199254740991.00001",
  );
});
test("Track P settlement, freshness and exposure", () => {
  assert.equal(scenario("12", "1", "0.25"), "3.75");
  assert.equal(scenario("12", "1", "1.1"), undefined);
  assert.deepEqual(
    groups([
      { key: "X", amount: "1.1" },
      { key: "X", amount: "0.2" },
    ]),
    [["X", "1.3"]],
  );
  assert.equal(fresh(new Date(100).toISOString(), 30101), false);
  assert.equal(fresh(new Date(101).toISOString(), 100), false);
  assert.equal(fresh(null, 100), false);
});
test("Track P requires matched fills, fees and basis", () => {
  const buy = {
    coin: "#14750",
    time: "1",
    side: "B",
    tradeId: "9",
    orderId: "1",
    quantity: "10",
    price: "0.3",
    fee: "0.01",
    feeToken: "USDC",
    start: "0",
    closed: "0",
  };
  const sell = {
    ...buy,
    price: "0.5",
    tradeId: "10",
    side: "A",
    time: "2",
    start: "10",
    closed: "2",
  };
  assert.deepEqual(
    verifiedPnL(
      holding,
      [buy, sell, { ...buy, time: "3", tradeId: "11" }],
      "5",
    ),
    { basis: "3", realized: "1.98", unrealized: "1.99" },
  );
  for (const rows of [
    [],
    [buy, buy],
    [{ ...buy, start: "1" }],
    [{ ...buy, feeToken: "HYPE" }],
    [{ ...buy, price: "0.2" }],
    [{ ...buy, coin: "#14751" }],
    [{ ...buy, closed: undefined }],
  ])
    assert.equal(verifiedPnL(holding, rows, "5"), undefined);
});
