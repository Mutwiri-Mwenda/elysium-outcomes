// Opt-in public reads only. No wallet connection, signatures or execution.
import { chromium, expect } from "@playwright/test";
import fs from "node:fs/promises";
if (process.env.HIP4_LIVE_STREAM !== "1")
  throw Error("Set HIP4_LIVE_STREAM=1 for public reads");
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
const artifacts =
  process.env.ARTIFACT_DIR || "../experiments/track-ef/live-browser";
const id = process.env.HIP4_HISTORY_OUTCOME || "53892";
await fs.mkdir(artifacts, { recursive: true });
const browser = await chromium.launch({ channel: "chrome" });
try {
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
  });
  const page = await context.newPage();
  const errors = [],
    writes = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  await page.goto(`${base}/markets/${id}`);
  const chart = page.getByLabel("Historical probability chart");
  const response = page.waitForResponse(
    (r) =>
      r.url().includes(`/markets/${id}/book/0/history?`) &&
      r.url().includes("range=7d"),
  );
  await chart.getByRole("button", { name: "7D", exact: true }).click();
  const history = await (await response).json();
  if (history.native.status !== "available" || !history.native.candles.length)
    throw Error("No native history in selected live window");
  await chart
    .getByRole("button", { name: "Native traded prices", exact: true })
    .click();
  await expect(chart).toContainText("Hyperliquid native traded prices");
  await expect(chart.getByLabel("Chart observation")).toBeVisible();
  await expect(chart).toContainText(
    `${history.native.candles.length} observations`,
  );
  await page.screenshot({
    path: artifacts + "/native-mainnet-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 1200 });
  await chart.scrollIntoViewIfNeeded();
  await page.screenshot({
    path: artifacts + "/native-mainnet-mobile.png",
    fullPage: false,
    animations: "disabled",
  });
  await chart
    .getByRole("button", { name: "Quote midpoint", exact: true })
    .click();
  await expect(
    chart.getByRole("button", { name: "Quote midpoint", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  await fs.writeFile(
    artifacts + "/native-history-response.json",
    JSON.stringify(history, null, 2) + "\n",
  );
  await fs.writeFile(
    artifacts + "/native-history-results.json",
    JSON.stringify(
      {
        verified: true,
        source: "actual public Hyperliquid native candles",
        network: "mainnet",
        outcome: id,
        coin: history.coin,
        candles: history.native.candles.length,
        coverageStart: history.coverageStart,
        coverageEnd: history.coverageEnd,
        viewports: [1440, 390],
        pageErrors: errors,
        financialWrites: writes,
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    `Native history rendered: ${history.native.candles.length} actual candles for ${history.coin}; desktop/mobile and source switching passed.`,
  );
} finally {
  await browser.close();
}
