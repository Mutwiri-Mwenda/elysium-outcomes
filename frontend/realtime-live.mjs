// Explicit opt-in public observations only. This script never connects a wallet
// and never calls a signing, funding or execution endpoint.
import { chromium, expect } from "@playwright/test";
import fs from "node:fs/promises";
if (process.env.HIP4_LIVE_STREAM !== "1")
  throw Error("Set HIP4_LIVE_STREAM=1 to allow public live market reads.");
const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
const artifactDir =
  process.env.ARTIFACT_DIR || "../experiments/track-d/browser";
await fs.mkdir(artifactDir, { recursive: true });
const browser = await chromium.launch({ channel: "chrome" });
try {
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
  });
  await context.addInitScript(() => {
    sessionStorage.setItem("elysium-network", "testnet");
    window.__liveEvents = [];
    const Original = window.EventSource;
    window.EventSource = class extends Original {
      constructor(...args) {
        super(...args);
        this.addEventListener("market", (e) => {
          try {
            const value = JSON.parse(e.data);
            window.__liveEvents.push(value);
            if (window.__liveEvents.length > 30) window.__liveEvents.shift();
          } catch {}
        });
      }
    };
  });
  const page = await context.newPage();
  const errors = [];
  const writes = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("request", (r) => {
    if (new URL(r.url()).pathname.startsWith("/api/") && r.method() !== "GET")
      writes.push(r.url());
  });
  await page.goto(baseURL + "/markets/11074");
  const status = page.getByTestId("market-stream-status");
  await expect(status).toContainText("live", { timeout: 45000 });
  await expect(status).toContainText("testnet");
  await expect(page.locator(".book-tables")).toContainText("#110740");
  const current = () =>
    page.evaluate(() => window.__liveEvents.filter((e) => e.fresh && e.data));
  const first = (await current()).at(-1);
  const second = await context.newPage();
  await second.goto(baseURL + "/markets/11074");
  await expect(second.getByTestId("market-stream-status")).toContainText(
    "live",
    { timeout: 30000 },
  );
  const other = await second.evaluate(() =>
    window.__liveEvents.filter((e) => e.fresh && e.data).at(-1),
  );
  if (
    first.interestGeneration !== other.interestGeneration ||
    first.connectionGeneration !== other.connectionGeneration
  )
    throw Error("same market tabs did not share stream identity");
  await second.close();
  const timestampAfterClose = (await current()).at(-1).data.time;
  await expect
    .poll(async () => (await current()).at(-1).data.time, { timeout: 30000 })
    .not.toBe(timestampAfterClose);
  await expect
    .poll(async () => new Set((await current()).map((e) => e.data.time)).size, {
      timeout: 30000,
    })
    .toBeGreaterThan(1);
  await expect(status).toContainText("live");
  await page.screenshot({
    path: artifactDir + "/live-testnet-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({
    path: artifactDir + "/live-testnet-mobile.png",
    fullPage: true,
  });
  const events = await current();
  const result = {
    verified: true,
    source: "actual Hyperliquid testnet public observations",
    network: "testnet",
    outcome: "11074",
    side: "0",
    coin: "#110740",
    observations: events.map((e) => ({
      time: e.data.time,
      receivedAt: e.receivedAt,
      bestBid: e.data.bestBid ?? null,
      bestAsk: e.data.bestAsk ?? null,
      bidDepth: e.data.bidDepth,
      connectionGeneration: e.connectionGeneration,
      interestGeneration: e.interestGeneration,
    })),
    distinctSourceTimestamps: [...new Set(events.map((e) => e.data.time))],
    distinctPrices: [
      ...new Set(
        events.map((e) =>
          JSON.stringify([e.data.bestBid ?? null, e.data.bestAsk ?? null]),
        ),
      ),
    ],
    twoTabsSharedIdentity: true,
    remainingTabUpdatedAfterOtherClosed: true,
    pageErrors: errors,
    financialApiWrites: writes,
    actualPriceMovementObserved:
      new Set(
        events.map((e) =>
          JSON.stringify([e.data.bestBid ?? null, e.data.bestAsk ?? null]),
        ),
      ).size > 1,
  };
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  await fs.writeFile(
    artifactDir + "/live-result.json",
    JSON.stringify(result, null, 2) + "\n",
  );
  console.log(JSON.stringify(result));
} finally {
  await browser.close();
}
