import { chromium, expect } from "@playwright/test";
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (r.url().includes("coingecko.com") || r.method() !== "GET")
      errors.push("unexpected external or non-read request");
  });
  const missing = await page.request.get(base + "/api/underlyings");
  expect((await missing.json()).state).toBe("unavailable");
  let stale = false;
  await page.route(/\/api\/underlyings(\/BTC)?$/, (route) => {
    const iso = (delta) => new Date(Date.now() + delta).toISOString();
    const info = {
      provider: "coingecko",
      currency: "USD",
      state: "fresh",
      observedAt: iso(0),
    };
    if (route.request().url().endsWith("/BTC")) {
      return route.fulfill({
        json: {
          ...info,
          symbol: "BTC",
          freshUntil: iso(60000),
          points: [
            { at: iso(-3600000), price: "79.55" },
            { at: iso(0), price: "80" },
          ],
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
  await page.route("**/api/markets?*", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.data.find((m) => m.id === "62958").underlying = {
      symbol: "BTC",
      threshold: "100",
    };
    await route.fulfill({ json });
  });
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
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(base + "/markets/62958");
  await expect(panel).toContainText("Up $20 (≈ 25%)");
  expect(
    await panel.evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
  ).toBeTruthy();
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
