import AxeBuilder from "@axe-core/playwright";
import { chromium, expect } from "@playwright/test";
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const context = await browser.newContext();
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (r.url().includes("coingecko.com") || r.method() !== "GET")
      errors.push("unexpected external or non-read request");
  });
  const missing = await page.request.get(base + "/api/underlyings");
  expect((await missing.json()).state).toBe("unavailable");
  let stale = false;
  let chartRequests = 0,
    older = 0;
  await page.route("**/api/underlyings**", (route) => {
    const iso = (delta) => new Date(Date.now() + delta).toISOString();
    const info = {
      provider: "coingecko",
      currency: "USD",
      state: "fresh",
      observedAt: iso(0),
    };
    const [symbol, kind, interval, page] = new URL(
      route.request().url(),
    ).pathname
      .split("/")
      .slice(3);
    if (symbol) {
      const perp = kind === "perp";
      const step = perp && interval === "5m" ? 300000 : 14400000;
      if (!perp) chartRequests++;
      const end = Math.floor(Date.now() / step) * step;
      const n = page === "live" ? 1 : 42;
      if (page === "1") older++;
      const bars = Array.from({ length: n }, (_, i) => ({
        time: end - (n - i - (perp ? 1 : 0) + (page === "1" ? 42 : 0)) * step,
        open: String(76 + (i % 3)),
        close: String(78 + (i % 4)),
        low: "74",
        high: "82",
      }));
      return route.fulfill({
        json: {
          ...info,
          symbol,
          provider: perp ? "hyperliquid-perp" : "coingecko",
          intervalMs: step,
          bars,
        },
      });
    }
    const btc = {
      price: "80",
      change24h: "-0.125",
      marketCap: "2000000",
      volume24h: "300",
      sourceAt: iso(stale ? -1800000 : -60000),
      freshUntil: iso(stale ? -60000 : 600000),
      state: stale ? "stale" : "fresh",
    };
    return route.fulfill({ json: { ...info, quotes: { BTC: btc } } });
  });
  await page.route(
    /\/api\/markets\?network=(mainnet|testnet)$/,
    async (route) => {
      const response = await route.fetch();
      const json = await response.json();
      json.data.find((m) => m.id === "62958").underlying = {
        symbol: "BTC",
        threshold: "100",
      };
      await route.fulfill({ json });
    },
  );
  const panel = page.getByRole("region", { name: "Underlying asset metrics" });
  for (const path of ["/markets", "/markets?view=signals"]) {
    await page.goto(base + path);
    await expect(panel).toContainText("BTC · $80");
    await expect(panel).toContainText("ETH · Unavailable");
    await expect(
      panel.getByRole("link", { name: "Data provided by CoinGecko" }),
    ).toHaveAttribute("href", "https://www.coingecko.com/en/api");
  }
  await panel.getByRole("button", { name: /View BTC/ }).click();
  await expect(
    panel.getByRole("img", { name: "BTC historical USD prices" }),
  ).toBeVisible();
  const chart = panel.getByRole("region", {
    name: "BTC underlying price chart",
  });
  await expect(chart.locator("canvas").first()).toBeVisible();
  const inspect = chart.getByRole("slider", { name: "Inspect candle" });
  await inspect.press("Home");
  await expect(inspect).toHaveValue("0");
  await inspect.press("End");
  const requests = chartRequests;
  const interval = chart.getByLabel("Candle interval");
  await expect(interval.locator('option[value="1s"]')).toBeDisabled();
  await expect(
    chart.getByRole("button", { name: "ALL", exact: true }),
  ).toBeDisabled();
  for (const name of [
    "Line",
    "Area",
    "Candles",
    "Zoom in",
    "Zoom out",
    "Fit chart",
    "Fullscreen chart",
  ]) {
    await chart.getByRole("button", { name, exact: true }).click();
  }
  await expect(
    chart.getByRole("button", { name: "Exit fullscreen" }),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await chart.getByRole("button", { name: "1D", exact: true }).click();
  await chart.getByRole("button", { name: "7D", exact: true }).click();
  expect(chartRequests).toBe(requests);
  const violations = (
    await new AxeBuilder({ page }).include(".pulse").analyze()
  ).violations;
  expect(violations.map((v) => v.id)).toEqual([]);
  if (process.env.ARTIFACT_DIR)
    await panel.screenshot({
      path: process.env.ARTIFACT_DIR + "/pulse-fixture-desktop.png",
    });
  await chart.getByLabel("Chart source").selectOption("hyperliquid-perp");
  await interval.selectOption("10m");
  await expect(chart).toContainText("10m from 5m bars");
  await chart.getByRole("button", { name: "Load earlier bars" }).click();
  await expect.poll(() => older).toBe(1);
  await expect
    .poll(async () => Number(await inspect.getAttribute("max")))
    .toBeGreaterThan(30);
  await expect(chart.locator("canvas").first()).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(base + "/markets/62958");
  await expect(panel).toContainText("Up $20 (≈ 25%)");
  expect(
    await panel.evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
  ).toBeTruthy();
  await panel.getByRole("button", { name: /View BTC/ }).click();
  await expect(panel.locator("canvas").first()).toBeVisible();
  await expect(panel).toContainText("Target $100");
  if (process.env.ARTIFACT_DIR)
    await panel.screenshot({
      path: process.env.ARTIFACT_DIR + "/pulse-fixture-mobile.png",
    });
  stale = true;
  await page.reload();
  await expect(panel).toContainText("Stale");
  await expect(panel).not.toContainText("Up $20");
  expect(errors).toEqual([]);
  console.log(
    "Underlying attribution, chart, terminal distance, stale and unavailable states passed.",
  );
} finally {
  await browser.close();
}
