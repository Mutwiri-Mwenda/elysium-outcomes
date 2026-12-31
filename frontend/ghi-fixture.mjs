import { verifyResearchInvalidation } from "./research-race.mjs";
import { chromium, expect } from "@playwright/test";
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
const b = await chromium.launch({ channel: "chrome" });
try {
  const p = await b.newPage();
  const errors = [],
    writes = [];
  p.on("pageerror", (e) => errors.push(String(e)));
  p.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  await p.goto(base + "/markets");
  await p.getByLabel("Card view").click();
  await expect(
    p.getByRole("article").filter({ hasText: /linked definitions/ }).first(),
  ).toBeVisible();
  await expect(p.locator(".coverage-line")).toContainText("0 fresh");
  await p.goto(base + "/markets?view=signals");
  await expect(p.locator("main")).toContainText("No evidence-backed signals");
  await p.getByLabel("Ask Kataret question").fill("Audit available liquidity");
  await p.getByRole("button", { name: "Research →", exact: true }).click();
  await expect(p.getByLabel("Research results")).toContainText(
    "DETERMINISTIC TOOL REPORT",
  );
  await expect(p.getByLabel("Research results")).toContainText(
    "unavailable or stale",
  );
  await verifyResearchInvalidation(p);
  await p.goto(base + "/liquidity");
  await expect(p.locator(".liquidity-summary")).toContainText("FRESH BOOKS0");
  await p.getByLabel("Source network").selectOption("testnet");
  await expect(p.locator(".liquidity-table tbody tr")).toHaveCount(0);
  await p.goto(base + "/markets?view=catalysts&network=testnet");
  await expect(p.locator(".catalyst-radar")).toBeVisible();
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  console.log(
    "Fixture discovery, grouped cards, empty signals, deterministic research, liquidity unknown states, delayed-research invalidation and network isolation passed.",
  );
} finally {
  await b.close();
}
