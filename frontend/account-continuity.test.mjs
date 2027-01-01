import assert from "node:assert/strict";
import test from "node:test";
import {
  accountPerformance,
  verifiedPnL,
  historyImport,
} from "./src/lib/portfolio.ts";

const trade = {
  coin: "#14750",
  tradeId: "9007199254740997",
  price: "0.3",
  quantity: "10",
  fee: "0.01",
  feeToken: "USDC",
  side: "B",
  start: "0",
  closed: "0",
  time: "1",
};
const open = { coin: "+14750", total: "10", hold: "0", entryNotional: "3" };
const flat = { coin: "+14751", total: "0", hold: "0", entryNotional: "0" };
test("aggregate reconciled open and closed inventory with rebates, no double builder debit", () => {
  const fills = [
    trade,
    { ...trade, coin: "#14751", tradeId: "2", builderFee: "0.005" },
    {
      ...trade,
      side: "A",
      price: "0.4",
      start: "10",
      closed: "1",
      fee: "-0.001",
      time: "2",
      tradeId: "3",
      coin: "#14751",
    },
  ];
  const rows = [
    { b: open, pnl: verifiedPnL(open, fills, "5") },
    { b: flat, pnl: verifiedPnL(flat, fills) },
  ];
  assert.deepEqual(accountPerformance([open, flat], rows, fills), {
    realized: "0.991",
    unrealized: "1.99",
    net: "2.981",
  });
  assert.equal(accountPerformance([open], rows.slice(0, 1), fills), undefined);
  assert.equal(
    accountPerformance([open, flat], rows.slice(1), fills),
    undefined,
  );
  assert.equal(
    accountPerformance([open, flat], [...rows, rows[0]], fills),
    undefined,
  );
  assert.equal(
    accountPerformance(
      [open],
      [{ b: open, pnl: verifiedPnL(open, [trade]) }],
      [trade],
    ),
    undefined,
  );
  for (const change of [
    { start: "1" },
    { feeToken: "OTHER" },
    { closed: "1" },
    { quantity: "9" },
  ])
    assert.equal(verifiedPnL(open, [{ ...trade, ...change }], "5"), undefined);
});
test("history counts all assets, freezes end and rejects duplicates, drift and non-progress", () => {
  const first = {
    kind: "history",
    start: "0",
    end: "100",
    sourceCount: 1998,
    rows: [trade],
    next: "42",
  };
  const next = {
    ...first,
    start: "42",
    sourceCount: 1,
    rows: [],
    next: undefined,
  };
  const history = historyImport();
  assert.equal(history.append(first), "&start=42&end=100&remaining=8002");
  assert.equal(history.append(next), "");
  assert.equal(history.count, 1999);
  for (const change of [
    { start: "43" },
    { end: "101" },
    { next: "42" },
    { rows: [{ ...trade, time: "45" }] },
    { sourceCount: 2001 },
  ]) {
    const imported = historyImport();
    imported.append(first);
    assert.throws(() => imported.append({ ...next, ...change }));
  }
});
