import { chromium, expect } from "@playwright/test";
import fs from "node:fs/promises";
import AxeBuilder from "@axe-core/playwright";
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
const control = process.env.CONTROL_API_URL || "http://127.0.0.1:8080";
const artifacts = process.env.ARTIFACT_DIR || ".playwright-artifacts/terminal";
await fs.mkdir(artifacts, { recursive: true });
const browser = await chromium.launch({ channel: "chrome" });
try {
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
    hasTouch: true,
  });
  const page = await context.newPage();
  const errors = [],
    writes = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  await page.goto(base + "/markets/62958");
  const chart = page.getByLabel("Historical probability chart");
  await expect(chart).toContainText("Controlled chart fixture");
  await expect(chart.getByLabel("Chart observation")).toBeVisible();
  await chart.getByRole("button", { name: "15M", exact: true }).click();
  await expect(
    chart.getByRole("button", { name: "15M", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(chart.getByLabel("Chart observation")).toBeVisible();
  await chart.getByLabel("Chart observation").focus();
  await page.keyboard.press("ArrowLeft");
  const update = async (price, shape = "", connected = true) => {
    const r = await fetch(
      `${control}/__test/update?price=${price}&shape=${shape}&connected=${connected}`,
    );
    if (!r.ok) throw Error("controlled update failed");
  };
  await update("0.40");
  await expect(page.getByTestId("market-stream-status")).toContainText("live");
  const before = await chart.locator("svg path").first().getAttribute("d");
  const seriesBefore = await chart
    .locator("svg path")
    .first()
    .getAttribute("stroke");
  await update("0.50");
  await expect(page.locator(".book-metrics")).toContainText("0.50");
  await expect
    .poll(() => chart.locator("svg path").first().getAttribute("d"))
    .not.toBe(before);
  await expect(chart.locator("svg path").first()).toHaveAttribute(
    "stroke",
    seriesBefore,
  );
  await page
    .getByRole("button", { name: "Use ask price 0.60", exact: true })
    .click();
  await expect(page.getByLabel("Limit price", { exact: true })).toHaveValue(
    "0.60",
  );
  await page.getByLabel("Time in force").selectOption("Gtc");
  await page.getByLabel("Exact quantity", { exact: true }).fill("10");
  const draft = page.getByLabel("Offline order preparation");
  await expect(draft).toContainText("Insufficient displayed liquidity");
  await expect(draft).toContainText("0.54");
  await expect(draft.getByTestId("draft-notional")).toHaveText("6");
  await page
    .getByRole("button", { name: "Preview authorization", exact: true })
    .click();
  await expect(page.getByLabel("Authorization preview")).toContainText(
    "no signature or order will be sent",
  );
  await expect(page.getByLabel("Authorization preview")).toContainText(
    "Fees are unknown",
  );
  const downloadEvent = page.waitForEvent("download");
  await page.getByRole("button", { name: "Save draft", exact: true }).click();
  const download = await downloadEvent;
  const exported = JSON.parse(await fs.readFile(await download.path(), "utf8"));
  if (exported.executable !== false || exported.signature || exported.nonce)
    throw Error("unsafe export");
  await page.getByLabel("Direction", { exact: true }).selectOption("sell");
  await page.getByLabel("Limit price", { exact: true }).fill("0.30");
  await page.getByLabel("Exact quantity", { exact: true }).fill("4");
  await expect(draft).toContainText("0.45");
  const shapeChecks = [];
  for (const shape of ["one-sided", "crossed", "empty"]) {
    await update("0.40", shape);
    await expect(page.locator(".book-metrics")).toContainText("Unavailable");
    shapeChecks.push(shape);
  }
  await update("0.40");
  await page.getByLabel("Direction", { exact: true }).selectOption("buy");
  await page.getByLabel("Limit price", { exact: true }).fill("0.60");
  await page.getByLabel("Quote amount", { exact: true }).fill("6");
  await expect(page.getByLabel("Exact quantity", { exact: true })).toHaveValue(
    "10",
  );
  const a11y = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  if (a11y.violations.length)
    throw Error(
      JSON.stringify(
        a11y.violations.map((v) => ({
          id: v.id,
          nodes: v.nodes.map((n) => n.target),
        })),
      ),
    );
  const views = [];
  for (const width of [1440, 1280, 1024, 768, 390, 360]) {
    await page.setViewportSize({ width, height: 1000 });
    await page.locator("h1").scrollIntoViewIfNeeded();
    await page.locator(".terminal-sidebar").evaluate((node) => {
      node.scrollTop = 0;
    });
    await page.screenshot({
      path: `${artifacts}/terminal-${width}.png`,
      fullPage: true,
    });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    );
    if (overflow) throw Error(`page overflow ${width}`);
    views.push({ width, overflow });
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await chart
    .getByLabel("Chart observation")
    .tap({ position: { x: 10, y: 5 } });
  await page.locator(".terminal-quicktrade").click();
  await expect(page.getByLabel("Limit price", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: /No.*Side 1/ }).click();
  await expect(page.getByLabel("Exact quantity", { exact: true })).toHaveValue(
    "",
  );
  await update("0.40");
  await expect(page.locator(".book-tables")).toContainText("#629581");
  await page.getByLabel("Source network").selectOption("testnet");
  await update("0.50");
  await expect(page.getByTestId("market-stream-status")).toContainText(
    "testnet",
  );
  await expect(chart).toContainText("Controlled chart fixture");
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  await fs.writeFile(
    artifacts + "/terminal-results.json",
    JSON.stringify(
      {
        verified: true,
        source: "controlled test-only quotes and recorded history",
        features: [
          "real Go history API",
          "real Go SSE through built Next",
          "interactive timeframes and crosshair",
          "live chart update",
          "click book to draft",
          "buy/sell and quote/share inputs",
          "exact VWAP/slippage/partial fills",
          "safe draft export",
          "empty/one-sided/crossed books",
          "market/network isolation",
          "mobile trade navigation",
        ],
        views,
        axeViolations: 0,
        pageErrors: errors,
        financialWrites: writes,
        shapeChecks,
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    "Controlled terminal, historical/live charts, exact order previews, responsive layout and accessibility passed.",
  );
} finally {
  await browser.close();
}
