// Controlled acceptance only. All seeded observations originate in the Go _test harness.
import { chromium, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import fs from "node:fs/promises";
const base = process.env.BASE_URL || "http://127.0.0.1:3000",
  control = process.env.CONTROL_API_URL || "http://127.0.0.1:8080",
  dir = process.env.ARTIFACT_DIR || ".playwright-artifacts/ghi";
await fs.mkdir(dir, { recursive: true });
const b = await chromium.launch({ channel: "chrome" });
try {
  const c = await b.newContext({
    viewport: { width: 1440, height: 1000 },
    hasTouch: true,
    reducedMotion: "reduce",
    permissions: ["clipboard-read", "clipboard-write"],
  });
  const p = await c.newPage();
  const errors = [],
    writes = [],
    views = [],
    a11y = [];
  p.on("pageerror", (e) => errors.push(String(e)));
  p.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  await p.goto(base + "/markets");
  await p.getByText("Data coverage and market tools", { exact: true }).click();
  await expect(p.getByText(/Controlled test scenario/)).toBeVisible();
  const feature = p.getByRole("region", { name: "Featured market" });
  const trade = feature.getByRole("link", { name: "Trade", exact: true });
  await expect(trade).toHaveAttribute(
    "href",
    "/markets/62958?network=mainnet&side=0#trade-ticket",
  );
  await expect(
    feature.getByRole("term").filter({ hasText: /midpoint/ }),
  ).toBeVisible();
  await expect(
    feature.getByRole("definition").filter({ hasText: /^55%$/ }),
  ).toBeVisible();
  const cards = p.getByRole("article");
  const groups = cards.filter({ hasText: /linked definitions/ });
  await expect(groups.first()).toBeVisible();
  const table = p.getByRole("table", {
    name: "Markets with indicative side prices",
  });
  const market = p.getByRole("link", { name: /#62958$/ });
  const search = p.getByRole("textbox", { name: "Search markets" });
  await search.fill("62958");
  await expect(table.getByRole("row")).toHaveCount(2);
  await expect(
    table
      .getByRole("row")
      .filter({ has: market })
      .getByRole("cell", { name: /^55%/ }),
  ).toBeVisible();
  await p.getByRole("link", { name: "Card view" }).click();
  await expect(cards).toHaveCount(1);
  const card = cards.filter({ has: market });
  await expect(card.getByRole("link", { name: "Yes 55%" })).toBeVisible();
  const no = card.getByRole("link", { name: /^No / });
  await expect(no).toHaveAttribute(
    "href",
    "/markets/62958?network=mainnet&side=1",
  );
  await no.click();
  await expect(p).toHaveURL(base + "/markets/62958?network=mainnet&side=1");
  await expect(
    p.getByRole("button", { name: "No Side 1", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(p.getByLabel("Exact quantity", { exact: true })).toHaveValue("");
  await p.goto(base + "/markets?view=cards");
  await search.fill("62958");
  await expect(market).toBeVisible();
  const categories = p.getByRole("group", { name: "Market categories" });
  const sports = categories.getByRole("button", {
    name: "Sports",
    exact: true,
  });
  await sports.click();
  await expect(sports).toHaveAttribute("aria-pressed", "true");
  const empty = p.getByRole("heading", {
    name: "No markets match your search.",
  });
  await expect(empty).toBeVisible();
  await expect(market).toHaveCount(0);
  await search.clear();
  await expect(groups.first()).toBeVisible();
  await search.fill("62958");
  await categories.getByRole("button", { name: "All markets" }).click();
  await expect(market).toBeVisible();
  const grouped = p.getByRole("checkbox", { name: "Grouped questions" });
  await grouped.check();
  await expect(empty).toBeVisible();
  await search.clear();
  await expect(groups.first()).toBeVisible();
  await expect(cards.filter({ hasNotText: /linked definitions/ })).toHaveCount(
    0,
  );
  await search.fill("62958");
  await grouped.uncheck();
  await expect(market).toBeVisible();
  await search.clear();
  await p.getByRole("link", { name: "List view", exact: true }).click();
  await expect(table).toBeVisible();
  await expect(
    table.getByRole("columnheader", { name: "Midpoint" }),
  ).toBeVisible();
  await p.getByLabel("Sort markets").selectOption("depth");
  const rows = table.getByRole("row");
  await expect(rows.nth(1).getByRole("cell", { name: /^55%/ })).toBeVisible();
  await expect(rows.nth(5).getByRole("cell").nth(2)).toContainText(
    "Unavailable",
  );
  await p.goto(base + "/markets?view=catalysts");
  await p.getByLabel("Catalyst window").selectOption("24h");
  await expect(p.locator(".catalyst-row")).toContainText(
    "Reference price observation",
  );
  await p.goto(base + "/markets?view=activity");
  await expect(p.locator("table")).toContainText("Quote observation");
  await expect(p.locator("main")).toContainText("not executed trades");
  await p.goto(base + "/markets?view=signals");
  await expect(p.locator(".signal-card").first()).toBeVisible();
  await p.getByLabel("Signal status").selectOption("resolved");
  await expect(p.locator(".signal-card").first()).toContainText("resolved");
  await expect(p.locator(".signal-card").first()).toContainText("Hypothetical");
  await p.getByLabel("Signal status").selectOption("active");
  await expect(p.locator(".signal-card").first()).toContainText("active");
  await p.getByLabel("Signal type").selectOption("momentum");
  const first = p.locator(".signal-card").first();
  await first
    .getByText("Original evidence & calculation", { exact: true })
    .click();
  await expect(first.locator("pre")).toContainText("reference");
  await first.getByRole("button", { name: "Share", exact: true }).click();
  await expect(first.getByRole("status")).toContainText("Link copied");
  const signalLink = await first.locator("h2 a").getAttribute("href");
  await p
    .getByLabel("Ask Kataret question")
    .fill("Audit liquidity and spread risks");
  await p.getByRole("button", { name: "Research →", exact: true }).click();
  await expect(p.getByLabel("Research results")).toContainText(
    "DETERMINISTIC TOOL REPORT",
  );
  await expect(p.getByLabel("Research results")).toContainText("Market");
  await expect(p.locator("main")).toContainText(
    "optional AI unconfigured or unapproved",
  );
  await p.goto(base + signalLink);
  await expect(p.locator(".signal-card")).toBeVisible();
  await p
    .locator(".signal-card")
    .getByRole("link", { name: "Prepare draft", exact: true })
    .click();
  await expect(p.getByLabel("Exact quantity", { exact: true })).toHaveValue("");
  await expect(
    p.getByRole("button", { name: "Trading unavailable", exact: true }),
  ).toBeDisabled();
  await p.goto(base + "/liquidity");
  await expect(p.locator(".liquidity-table tbody tr")).toHaveCount(4);
  await p.getByLabel("Reference quote amount").selectOption("250");
  await p.locator(".liquidity-table input[type=checkbox]").nth(0).check();
  await p.locator(".liquidity-table input[type=checkbox]").nth(1).check();
  await expect(p.locator(".comparison-grid>div")).toHaveCount(2);
  await expect(p.locator(".execution-comparison")).toContainText("VWAP");
  const capture = async (name, path, width = 1440) => {
    await p.setViewportSize({ width, height: 1000 });
    await p.goto(base + path);
    await p.waitForTimeout(400);
    const overflow = await p.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    );
    if (overflow) {
      const boxes = await p.evaluate(() =>
        [...document.querySelectorAll("body *")]
          .filter((e) => e.getBoundingClientRect().right > innerWidth + 1)
          .slice(0, 12)
          .map((e) => ({
            tag: e.tagName,
            class: e.className,
            right: e.getBoundingClientRect().right,
          })),
      );
      throw Error(
        "Overflow " + name + " " + width + " " + JSON.stringify(boxes),
      );
    }
    await p.screenshot({
      path: `${dir}/${name}-${width}.png`,
      fullPage: true,
      animations: "disabled",
    });
    views.push({ name, width, overflow });
    if (width === 1440 || width === 390) {
      const audit = await new AxeBuilder({ page: p })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze();
      a11y.push({
        name,
        width,
        violations: audit.violations.map((v) => ({
          id: v.id,
          nodes: v.nodes.map((n) => n.target),
        })),
      });
      if (audit.violations.length) throw Error(JSON.stringify(a11y.at(-1)));
    }
  };
  for (const [name, path] of [
    ["overview", "/markets"],
    ["table", "/markets?view=table"],
    ["catalysts", "/markets?view=catalysts"],
    ["activity", "/markets?view=activity"],
    ["signals", "/markets?view=signals"],
    ["signal-detail", signalLink],
    ["liquidity", "/liquidity"],
  ])
    await capture(name, path);
  for (const width of [1280, 1024, 768, 390, 360])
    for (const [name, path] of [
      ["overview", "/markets"],
      ["signals", "/markets?view=signals"],
      ["liquidity", "/liquidity"],
    ])
      await capture(name, path, width);
  await p.setViewportSize({ width: 390, height: 844 });
  await p.goto(base + "/markets?view=signals");
  await p.getByLabel("Source network").selectOption("testnet");
  await expect(p.getByText(/4 fresh \/ 4 observed/)).toBeVisible();
  await expect(
    p.locator(".signal-card").first().locator("h2 a"),
  ).toHaveAttribute("href", /network=testnet/);
  await p.getByRole("button", { name: "Open navigation" }).click();
  await p
    .getByRole("navigation", { name: "Primary" })
    .getByRole("link", { name: "Liquidity", exact: true })
    .click();
  await expect(p.getByRole("heading", { name: "Liquidity." })).toBeVisible();
  await expect(p.getByLabel("Source network")).toHaveValue("testnet");
  await fetch(control + "/__test/stale?value=true");
  await expect
    .poll(
      async () => {
        const v = await (
          await fetch(control + "/api/intelligence?network=testnet")
        ).json();
        return v.data.fresh;
      },
      { timeout: 25000 },
    )
    .toBe(0);
  await p.goto(base + "/markets?view=signals&network=testnet");
  await p.getByLabel("Signal status").selectOption("unavailable");
  await expect(p.locator(".signal-card").first()).toContainText("unavailable");
  await fetch(control + "/__test/stale?value=false");
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  await fs.writeFile(
    dir + "/results.json",
    JSON.stringify(
      {
        verified: true,
        source:
          "controlled test-only quote observations and catalyst timestamp",
        views,
        a11y,
        pageErrors: errors,
        financialWrites: writes,
        workflows: [
          "binary and grouped cards",
          "search/category/table sorting",
          "correct side navigation",
          "verified catalyst",
          "quote activity",
          "active/resolved ledger and original evidence",
          "shareable signal identity",
          "deterministic research without AI credentials",
          "non-executable draft",
          "liquidity rankings and exact comparisons",
          "network isolation",
          "stale observations",
          "mobile navigation",
        ],
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    "GHI discovery, intelligence, research, signals and liquidity acceptance passed.",
  );
} finally {
  await b.close();
}
