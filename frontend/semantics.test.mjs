import { test } from "node:test";
import assert from "node:assert/strict";
import {
  outcomeIdentity,
  movementState,
  seriesColour,
} from "./src/lib/semantics.ts";
test("identity follows metadata labels only, independent of position and sign", () => {
  for (const label of ["Yes", "YES", "template:Yes"])
    assert.equal(outcomeIdentity(label), "yes");
  for (const label of ["No", "NO", "template:No"])
    assert.equal(outcomeIdentity(label), "no");
  for (const label of [
    "Up",
    "Down",
    "First",
    "Second",
    "Team A",
    "template:{shortNameA}",
    "0",
    "1",
  ])
    assert.equal(outcomeIdentity(label), "other");
});
test("all four outcome/movement combinations remain independent", () => {
  for (const label of ["Yes", "No"]) {
    assert.equal(movementState("0.01"), "positive");
    assert.equal(movementState("-0.01"), "negative");
    assert.equal(movementState("0.000"), "unchanged");
    for (const value of [undefined, null, "", "NaN"])
      assert.equal(movementState(value), "unavailable");
    assert.equal(outcomeIdentity(label), label.toLowerCase());
  }
  assert.equal(movementState("0.00000000000000000001"), "positive");
});
test("series colour is stable and never depends on latest movement", () => {
  assert.equal(seriesColour("Yes", "mainnet:10:0"), "var(--outcome-yes)");
  assert.equal(seriesColour("No", "mainnet:10:0"), "var(--outcome-no)");
  assert.equal(seriesColour("Team A", "x"), seriesColour("Team A", "x"));
  assert.notEqual(seriesColour("Team A", "x"), "var(--accent)");
});
