import { chromium, expect } from "@playwright/test";
import fs from "node:fs/promises";
const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
const artifacts = process.env.ARTIFACT_DIR || ".playwright-artifacts/track-d";
await fs.mkdir(artifacts, { recursive: true });
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 1000 },
  });
  const started = Date.now();
  let streamRequests = 0;
  page.on("request", (r) => {
    if (r.url().includes("/stream?")) streamRequests++;
  });
  const errors = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  await page.goto(baseURL + "/markets/62958");
  const status = page.getByTestId("market-stream-status");
  await expect(status).toContainText("connecting");
  const update = async (price, connected = true) => {
    const r = await fetch(
      `${process.env.CONTROL_API_URL || "http://127.0.0.1:8080"}/__test/update?price=${price}&connected=${connected}`,
    );
    if (!r.ok) throw Error("controlled publisher failed");
  };
  await update("0.40");
  await expect(status).toContainText("live");
  await expect(page.locator(".book-metrics")).toContainText("0.40");
  await expect(page.locator(".book-metrics")).toContainText("50%");
  await page.screenshot({
    path: artifacts + "/controlled-before.png",
    fullPage: true,
  });
  // Two independently flushed SSE events, through the real Go handler and
  // built Next rewrite. No page refresh, mocked EventSource or route fulfilment.
  await new Promise((r) => setTimeout(r, 1100));
  await update("0.50");
  await expect(page.locator(".book-metrics")).toContainText("0.50");
  await expect(page.locator(".book-metrics")).toContainText("55%");
  await expect(page.locator(".spread-strip")).toContainText("0.1");
  await expect(page.locator(".depth-row")).toContainText("9007199254740993");
  await page.screenshot({
    path: artifacts + "/controlled-after.png",
    fullPage: true,
  });
  await update("0.50", false);
  await expect(status).toContainText("reconnecting");
  await page.getByRole("button", { name: /Side 1/ }).click();
  await update("0.40");
  await expect(status).toContainText("live");
  await expect(page.locator(".book-tables")).toContainText("#629581");
  await page.getByLabel("Source network").selectOption("testnet");
  await update("0.50");
  await expect(status).toContainText("testnet");
  await expect(status).toContainText("live");
  const second = await browser.newPage();
  await second.goto(baseURL + "/markets/62958");
  await expect(second.getByTestId("market-stream-status")).toContainText(
    "live",
  );
  await second.close();
  await update("0.50");
  await expect(status).toContainText("live");
  // Age progresses even if no price changes; a quiet book becomes stale.
  await expect(status).toContainText("stale", { timeout: 20000 });
  await page.screenshot({
    path: artifacts + "/controlled-stale.png",
    fullPage: true,
  });
  // Keep the browser-facing stream open beyond Next's default 30s idle
  // timeout; one-second heartbeats must prevent an unnecessary reconnect.
  await new Promise((r) =>
    setTimeout(r, Math.max(0, 35000 - (Date.now() - started))),
  );
  if (streamRequests !== 3)
    throw Error(`Unexpected stream request count ${streamRequests}`);
  if (errors.length) throw Error(errors.join("\n"));
  await fs.writeFile(
    artifacts + "/controlled-result.json",
    JSON.stringify(
      {
        verified: true,
        source: "controlled test-only publisher",
        path: "Go SSE → built Next rewrite → browser EventSource → visible book and exact probability",
        prices: ["0.40", "0.50"],
        screenshots: [
          "controlled-before.png",
          "controlled-after.png",
          "controlled-stale.png",
        ],
        states: ["connecting", "live", "reconnecting", "stale"],
        networkAndSideSwitch: true,
        concurrentTabClosedWithoutInterruptingRemainingTab: true,
        proxyStayedOpenOver30Seconds: true,
        pageErrors: errors,
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    "Controlled Go SSE → Next proxy → browser updates, exact probability, side/network switching and staleness passed.",
  );
} finally {
  await browser.close();
}
