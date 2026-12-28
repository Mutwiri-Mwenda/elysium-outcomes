import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import {
  nativeAsset,
  nativeOrderJSON,
  notional,
} from "./src/lib/native-order.ts";
const vectors = JSON.parse(
  fs.readFileSync("../internal/hyperliquid/testdata/official-vectors.json"),
).vectors;
test("drafts exactly match every pinned official order action, without nonce or signature", () => {
  for (const v of vectors.filter((v) => v.action.type === "order")) {
    const order = v.action.orders[0],
      encoding = BigInt(order.a) - 100000000n;
    const action = nativeOrderJSON({
      outcome: (encoding / 10n).toString(),
      side: Number(encoding % 10n),
      direction: order.b ? "buy" : "sell",
      price: order.p,
      quantity: order.s,
      tif: order.t.limit.tif,
      clientOrderId: order.c,
    });
    assert.equal(action, JSON.stringify(v.action));
  }
});
test("exact financial values, canonical decimals and uint64 asset bounds", () => {
  assert.equal(notional("0.1", "9007199254740993"), "900719925474099.3");
  assert.equal(notional("0.1000", "20.000"), "2");
  assert.equal(nativeAsset("1844674407360955161", 1), "18446744073709551611");
  assert.equal(nativeAsset("1844674407360955162", 0), null);
  assert.equal(nativeAsset("01", 0), null);
  assert.equal(nativeAsset("1", 2), null);
  const action = nativeOrderJSON({
    outcome: "1844674407360955161",
    side: 1,
    direction: "sell",
    price: "0.1000",
    quantity: "20.000",
    tif: "Gtc",
    clientOrderId: "0x1234567890abcdef1234567890abcdef",
  });
  assert.ok(action.includes('"a":18446744073709551611'));
  assert.ok(action.includes('"p":"0.1","s":"20"'));
  for (const p of ["0", "1", "-0.1", "1e-1", "0.", "NaN", "0.000"])
    assert.equal(notional(p, "20"), null);
  for (const q of ["0", "-1", "1e10", "01"])
    assert.equal(notional("0.1", q), null);
});
