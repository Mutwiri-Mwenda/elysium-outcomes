import { chromium, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import fs from "node:fs/promises";
const out = process.env.ARTIFACT_DIR || ".playwright-artifacts";
await fs.mkdir(out, { recursive: true });
const browser = await chromium.launch({ channel: "chrome" });
try {
  for (const [name, width] of [
    ["desktop", 1440],
    ["tablet", 768],
    ["mobile", 390],
  ]) {
    const ctx = await browser.newContext({
      viewport: { width, height: 1000 },
      reducedMotion: "reduce",
    });
    const page = await ctx.newPage();
    const errors = [];
    page.on("pageerror", (err) => errors.push(err.message));
    await page.goto(process.env.BASE_URL + "/portfolio");
    await page.getByText("Explore captured account").click();
    const risk = page.getByRole("region", { name: "Portfolio intelligence" });
    await expect(risk.getByText("12 USDC", { exact: true })).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({
      path: out + "/portfolio-" + name + ".png",
      fullPage: true,
    });
    await expect(
      risk.getByRole("button", { name: "Recent fills" }),
    ).toBeDisabled();
    const slider = risk.getByRole("slider");
    await slider.focus();
    await slider.press("Home");
    await expect(risk.getByText("0 USDC", { exact: true })).toBeVisible();
    await risk.getByLabel("Scenario holding").selectOption("+14751");
    await expect(risk.getByText("1 USDC", { exact: true })).toBeVisible();
    await risk.getByRole("button", { name: "Category" }).click();
    await expect(
      risk.getByRole("button", { name: "Category" }),
    ).toHaveAttribute("aria-pressed", "true");
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth > innerWidth,
      ),
    ).toBe(false);
    const result = await new AxeBuilder({ page })
      .include(".risk")
      .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
      .analyze();
    expect(result.violations.map((v) => v.id)).toEqual([]);
    expect(errors).toEqual([]);
    console.log(name, "passed");
    await ctx.close();
  }
  // Controlled responses exercise live-only UI paths without contacting a provider.
  const page = await browser.newPage();
  const owner = "0x" + "1".repeat(40);
  let settled = false;
  const account = "/api/balances/" + owner;
  const market = "/api/markets/1475";
  const holding = {
    coin: "+14750",
    outcome: "1475",
    side: "0",
    total: "10",
    hold: "2",
    entryNotional: "3",
  };
  await page.route("**/api/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    const time = String(Date.now());
    const json = {
      network: "testnet",
      mode: "upstream",
      observedAt: new Date().toISOString(),
      provenance: {
        provider: "hyperliquid",
        kind: "http_observation",
        sourceTimestamp: null,
      },
    };
    if (path === account) Object.assign(json, { owner, data: [holding] });
    else if (
      path === market + "/book/0" ||
      path === market + "/settlement" ||
      path === account + "/1475/0"
    ) {
      json.provenance = {
        provider: "elysium",
        kind: "sequencer_attested",
        sourceTimestamp: time,
        snapshot: {
          epoch: "7",
          coreHeight: "123",
          coreTimeMs: time,
          ageMs: "0",
        },
      };
      if (path.endsWith("settlement")) {
        if (!settled) {
          json.provenance.outcomeStatus = 1;
          json.data = null;
          return route.fulfill({ json });
        }
        json.provenance.outcomeStatus = 3;
        json.data = {
          id: "1475",
          status: 3,
          details: "Unavailable",
          authentication: "Sequencer-attested",
        };
      } else if (path.startsWith(account))
        Object.assign(json, { owner, data: [holding] });
      else
        json.data = {
          coin: "#14750",
          time,
          bids: [{ price: "0.4", quantity: "3", orders: "1" }],
          asks: [{ price: "0.6", quantity: "4", orders: "1" }],
        };
    } else if (path === account + "/fills") {
      json.owner = owner;
      json.data = {
        owner,
        kind: "fills",
        sourceCount: 1,
        rows: [
          {
            coin: "#14750",
            side: "B",
            time,
            orderId: "1",
            tradeId: "2",
            quantity: "10",
            price: "0.3",
            start: "0",
            closed: "0",
            fee: "0.01",
            feeToken: "USDC",
          },
        ],
      };
    } else if (path === account + "/orders") {
      json.owner = owner;
      json.data = {
        owner: "0x" + "2".repeat(40),
        kind: "orders",
        sourceCount: 0,
        rows: [],
      };
    } else if (path === "/api/markets")
      json.data = [
        {
          id: "1475",
          name: "Controlled",
          description: "",
          category: "Test",
          sides: ["Yes", "No"],
          groups: [],
          quote: "USDC",
        },
      ];
    else return route.continue();
    return route.fulfill({ json });
  });
  await page.goto(process.env.BASE_URL + "/portfolio?network=testnet");
  await page.getByLabel("Source network").selectOption("testnet");
  await page.getByLabel("Public account address").fill(owner);
  await page.getByRole("button", { name: "View balances" }).click();
  const risk = page.getByRole("region", { name: "Portfolio intelligence" });
  await expect(risk.getByText("Elysium · pin 123")).toBeVisible();
  await risk.getByRole("button", { name: "Recent fills" }).click();
  await expect(
    risk.getByRole("cell", { name: "1.99", exact: true }),
  ).toBeVisible();
  await risk.getByRole("button", { name: "Open orders" }).click();
  await expect(risk.getByText("Activity unavailable.")).toBeVisible();
  settled = true;
  await risk.getByRole("button", { name: "Refresh" }).click();
  await expect(risk.getByText("Settled · payout unavailable")).toBeVisible();
  await expect(risk.getByRole("slider")).toHaveCount(0);
  await expect(
    risk.getByRole("cell", { name: "1.99", exact: true }),
  ).toHaveCount(0);
  console.log("Controlled provider, payout, P&L and owner checks passed");
} finally {
  await browser.close();
}
