import { chromium, expect } from "@playwright/test";
const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage();
  await page.route("**/api/markets?*", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.mode = "upstream";
    await route.fulfill({ response, json: body });
  });
  await page.addInitScript(() => {
    window.__streams = [];
    window.EventSource = class {
      constructor(url) {
        this.url = url;
        this.closed = false;
        window.__streams.push(this);
      }
      addEventListener(type, callback) {
        if (type === "market") this.callback = callback;
      }
      close() {
        this.closed = true;
      }
    };
  });
  let releaseREST;
  const heldREST = new Promise((resolve) => {
    releaseREST = resolve;
  });
  await page.route("**/api/markets/62958/book/0?*", async (route) => {
    const response = await route.fetch();
    await heldREST;
    await route.fulfill({ response });
  });
  await page.goto(baseURL + "/markets/62958");
  await expect.poll(() => page.evaluate(() => window.__streams.length)).toBe(1);
  const emit = async (price, override = {}) =>
    page.evaluate(
      ({ price, override }) => {
        const s = window.__streams.at(-1);
        const u = new URL(s.url, location.origin);
        const p = u.pathname.split("/");
        const outcome = p[3],
          side = p[5],
          encoding = (BigInt(outcome) * 10n + BigInt(side)).toString();
        const timestamp = String(Date.now());
        const event = {
          network: u.searchParams.get("network"),
          outcome,
          side,
          encoding,
          coin: "#" + encoding,
          state: "live",
          connected: true,
          fresh: true,
          connectionGeneration: "1",
          interestGeneration: "1",
          receivedAt: new Date().toISOString(),
          mode: "upstream",
          provenance: {
            provider: "hyperliquid",
            kind: "websocket_observation",
            sourceTimestamp: timestamp,
          },
          data: {
            coin: "#" + encoding,
            time: timestamp,
            bids: [{ price, quantity: "9007199254740993", orders: "1" }],
            asks: [{ price: "0.60", quantity: "2", orders: "1" }],
            bestBid: price,
            bestAsk: "0.60",
            midpoint: "0.5",
            spread: "0.2",
            relativeSpread: "0.4",
            bidDepth: "9007199254740993",
            bookState: "two-sided",
          },
          ...override,
        };
        s.callback({ data: JSON.stringify(event) });
      },
      { price, override },
    );
  await emit("0.40");
  await expect(page.getByTestId("market-stream-status")).toContainText("live");
  await expect(page.locator(".book-metrics")).toContainText("0.40");
  // Hold the actual initial REST response until the newer stream is visible.
  const restArrived = page.waitForResponse(
    (r) =>
      r.url().includes("/api/markets/62958/book/0?") &&
      !r.url().includes("/stream"),
  );
  releaseREST();
  await restArrived;
  await expect(page.locator(".book-metrics")).toContainText("0.40");
  await page.evaluate(() => window.__streams[0].onerror());
  await expect(page.getByTestId("market-stream-status")).toContainText(
    "reconnecting",
  );
  await expect.poll(() => page.evaluate(() => window.__streams.length)).toBe(2);
  await emit("0.40");
  await expect(page.getByTestId("market-stream-status")).toContainText("live");
  await page.getByRole("button", { name: /Side 1/ }).click();
  await expect.poll(() => page.evaluate(() => window.__streams.length)).toBe(3);
  if (
    !(await page.evaluate(() =>
      window.__streams.slice(0, 2).every((s) => s.closed),
    ))
  )
    throw Error("side switch leaked EventSource");
  await emit("0.50");
  await expect(page.locator(".book-metrics")).toContainText("0.50");
  // An invalid event must fail closed and retain the last accepted values.
  await emit("0.99", { network: "testnet" });
  await emit("0.99"); // A callback queued after closing the failed source is ignored.
  await expect(page.getByTestId("market-stream-status")).toContainText(
    "failed",
  );
  await expect(page.locator(".book-metrics")).toContainText("0.50");
  await page.goto(baseURL + "/markets");
  if (!(await page.evaluate(() => window.__streams.every((s) => s.closed))))
    throw Error("navigation leaked EventSource");
  // The final catalogue navigation starts a mocked metadata fetch. Drain its
  // route callback before disposing the browser context; preserve all assertions.
  await page.unrouteAll({ behavior: "wait" });
  console.log(
    "Stream rendering, side cleanup, REST precedence and invalid identity rejection passed.",
  );
} finally {
  await browser.close();
}
