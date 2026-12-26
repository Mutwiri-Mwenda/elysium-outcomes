// Explicit opt-in public reads. Never connect a wallet or request paid AI/execution.
import { chromium, expect } from "@playwright/test";
import fs from "node:fs/promises";
if (process.env.HIP4_LIVE_STREAM !== "1")
  throw Error(
    "Set HIP4_LIVE_STREAM=1 for bounded public observation verification",
  );
const base = process.env.BASE_URL || "http://127.0.0.1:3000",
  dir = process.env.ARTIFACT_DIR || "../experiments/track-ghi/live";
await fs.mkdir(dir, { recursive: true });
const b = await chromium.launch({ channel: "chrome" });
try {
  const c = await b.newContext({
    viewport: { width: 1440, height: 1000 },
    reducedMotion: "reduce",
  });
  const p = await c.newPage(),
    errors = [],
    writes = [];
  p.on("pageerror", (e) => errors.push(String(e)));
  p.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  await p.goto(base + "/markets");
  let captured;
  await expect
    .poll(
      async () => {
        const r = await fetch(base + "/api/intelligence?network=mainnet");
        if (!r.ok) return 0;
        captured = await r.json();
        if (captured.data.sourceKind !== "hyperliquid_public_quotes")
          throw Error("Not a public-data application");
        return captured.data.fresh;
      },
      { timeout: 45000 },
    )
    .toBeGreaterThan(0);
  if (captured.data.observed > 8 || captured.data.concurrentPerNetwork !== 4)
    throw Error("Scanner resource bound changed");
  const preview = p.getByRole("region", { name: "Featured market" });
  const trade = preview.getByRole("link", { name: "Trade", exact: true });
  const freshLinks = captured.data.rows
    .filter((row) => row.fresh)
    .map(
      (row) => `/markets/${row.market.id}?network=mainnet&side=0#trade-ticket`,
    );
  await expect
    .poll(async () => freshLinks.includes(await trade.getAttribute("href")))
    .toBe(true);
  await p.screenshot({
    path: dir + "/overview-desktop.png",
    fullPage: false,
    animations: "disabled",
  });
  await p.goto(base + "/markets?view=signals");
  await expect(p.locator("#research-desk")).toBeVisible();
  await p
    .getByLabel("Ask Kataret question")
    .fill("Audit observed liquidity and source freshness");
  await p.getByRole("button", { name: "Research →", exact: true }).click();
  await expect(p.getByLabel("Research results")).toContainText(
    "DETERMINISTIC TOOL REPORT",
  );
  await p.screenshot({
    path: dir + "/research-desktop.png",
    fullPage: false,
    animations: "disabled",
  });
  await p.goto(base + "/liquidity");
  await expect(p.locator(".liquidity-table tbody tr").first()).toBeVisible();
  await p.screenshot({
    path: dir + "/liquidity-desktop.png",
    fullPage: false,
    animations: "disabled",
  });
  const first = captured.data.rows.find((r) => r.fresh);
  await p.goto(base + `/markets/${first.market.id}?network=mainnet&side=0`);
  await expect(p.getByTestId("market-stream-status")).toContainText("live", {
    timeout: 30000,
  });
  await expect(p.locator(".book-tables")).toContainText("#" + first.encoding);
  await expect(
    p.getByRole("button", { name: "Trading unavailable", exact: true }),
  ).toBeDisabled();
  await p.goto(base + "/markets?view=signals");
  await p.getByLabel("Source network").selectOption("testnet");
  await expect(p.getByLabel("Source network")).toHaveValue("testnet");
  await p.setViewportSize({ width: 390, height: 1000 });
  await p.screenshot({
    path: dir + "/signals-testnet-mobile.png",
    fullPage: false,
    animations: "disabled",
  });
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  await fs.writeFile(
    dir + "/public-observations.json",
    JSON.stringify(captured, null, 2) + "\n",
  );
  await fs.writeFile(
    dir + "/results.json",
    JSON.stringify(
      {
        verified: true,
        source: "actual public Hyperliquid observations",
        network: "mainnet",
        catalogueCount: captured.data.catalogueCount,
        observed: captured.data.observed,
        fresh: captured.data.fresh,
        selected: captured.data.selected,
        signals: captured.data.signals.length,
        sourceTimestamps: captured.data.rows.map((r) => ({
          id: r.market.id,
          encoding: r.encoding,
          time: r.latest?.time,
          receivedAt: r.latest?.receivedAt,
          bookState: r.latest?.metrics.bookState,
        })),
        deterministicResearch: true,
        terminalSharedStream: true,
        mainnetExecution: "disabled",
        pageErrors: errors,
        financialWrites: writes,
        aiCalls: 0,
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    JSON.stringify({
      publicReadsVerified: true,
      observed: captured.data.observed,
      fresh: captured.data.fresh,
      signals: captured.data.signals.length,
      errors,
      writes,
    }),
  );
} finally {
  await b.close();
}
