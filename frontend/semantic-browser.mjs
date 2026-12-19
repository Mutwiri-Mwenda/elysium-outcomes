import { chromium, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import fs from "node:fs/promises";
const base = process.env.BASE_URL || "http://127.0.0.1:3000",
  dir = (process.env.ARTIFACT_DIR || ".playwright-artifacts") + "/semantics";
await fs.mkdir(dir, { recursive: true });
const b = await chromium.launch({ channel: "chrome" });
try {
  const c = await b.newContext({ viewport: { width: 1440, height: 1000 } });
  const p = await c.newPage();
  const errors = [],
    writes = [];
  p.on("pageerror", (e) => errors.push(String(e)));
  p.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  const source = await (
    await p.request.get(base + "/api/intelligence?network=mainnet")
  ).json();
  const cases = [
    ["Yes positive", "Yes", "5"],
    ["Yes negative", "Yes", "-5"],
    ["No positive", "No", "5"],
    ["No negative", "No", "-5"],
    ["Unchanged", "Yes", "0"],
    ["Unavailable", "No", undefined],
    ["Non-binary", "Home", "0"],
  ];
  const now = Date.now();
  const markets = cases.map(([name, label], i) => ({
    id: String(62958 + i),
    name,
    description: "Controlled semantic test",
    sides: [label, label === "No" ? "Yes" : label === "Yes" ? "No" : "Away"],
    category: "Other",
    groups: [],
    questions: [],
    quote: "USDC",
    status: "unknown",
  }));
  const row = (m, i) => ({
    market: m,
    encoding: m.id + "0",
    side: "0",
    network: "mainnet",
    fresh: i !== 5,
    state: i === 5 ? "stale" : "fresh",
    movement: cases[i][2],
    history: [],
    latest: {
      time: String(now),
      receivedAt: new Date(now).toISOString(),
      metrics: {
        midpoint: "0.5",
        bestBid: "0.4",
        bestAsk: "0.6",
        spreadBps: "4000",
        bidNotional: "400",
        bookState: "two-sided",
      },
      book: {
        coin: "#" + m.id + "0",
        time: String(now),
        bids: [{ price: "0.4", quantity: "1000", orders: "1" }],
        asks: [{ price: "0.6", quantity: "1000", orders: "1" }],
        bestBid: "0.4",
        bestAsk: "0.6",
        midpoint: "0.5",
      },
    },
  });
  const signals = markets.slice(0, 4).map((m, i) => {
    const positive = i % 2 === 0,
      refMid = positive ? "0.4" : "0.625",
      refBid = positive ? "0.3" : "0.6",
      refAsk = positive ? "0.5" : "0.65";
    const reference = {
      ...row(m, i).latest,
      time: String(now - 2400010),
      receivedAt: new Date(now - 2400010).toISOString(),
      metrics: {
        ...row(m, i).latest.metrics,
        midpoint: refMid,
        bestBid: refBid,
        bestAsk: refAsk,
        spreadBps: positive ? "5000" : "800",
      },
      book: {
        ...row(m, i).latest.book,
        midpoint: refMid,
        bestBid: refBid,
        bestAsk: refAsk,
        bids: [{ price: refBid, quantity: "1000", orders: "1" }],
        asks: [{ price: refAsk, quantity: "1000", orders: "1" }],
      },
    };
    return {
      source: "controlled_test",
      id: String(i + 1).padStart(32, "0"),
      network: "mainnet",
      outcome: m.id,
      side: "0",
      market: m,
      type: "momentum",
      headline: "Controlled " + m.name + " evaluation",
      explanation:
        "Controlled semantic test data, not actual public market activity.",
      risk: "No financial actions. Hypothetical evaluation excludes fees and slippage.",
      formula: "Reference-to-evaluation midpoint return",
      createdAt: new Date(now - 2400000).toISOString(),
      evaluateAt: new Date(now - 600000).toISOString(),
      reference,
      trigger: reference,
      status: "resolved",
      evaluation: row(m, i).latest,
      subsequent: [],
      performance: positive ? "25" : "-20",
    };
  });
  await p.route("**/api/markets?*", (r) =>
    r.fulfill({
      json: {
        network: "mainnet",
        mode: "fixture",
        observedAt: null,
        data: markets,
      },
    }),
  );
  await p.route("**/api/intelligence?*", (r) =>
    r.fulfill({
      json: {
        ...source,
        network: "mainnet",
        data: {
          ...source.data,
          sourceKind: "controlled_test",
          rows: markets.map(row),
          signals,
          observed: 7,
          fresh: 6,
          catalogueCount: 7,
        },
      },
    }),
  );
  await p.goto(base + "/markets?view=cards");
  await expect(p.locator(".coverage-line")).toContainText(
    "Controlled test scenario",
  );
  const observed = [];
  for (let i = 0; i < cases.length; i++) {
    const card = p
      .locator(".discovery-grid:not(.featured-observed) .binary-card")
      .filter({
        has: p.getByRole("heading", { name: cases[i][0], exact: true }),
      });
    await expect(card).toBeVisible();
    const chip = card.locator(".outcome-chip").first();
    const kind =
      cases[i][1] === "Yes" ? "yes" : cases[i][1] === "No" ? "no" : "other";
    await expect(chip).toHaveAttribute("data-outcome", kind);
    const movement = card.locator(".financial-movement");
    const state =
      i === 5
        ? "unavailable"
        : cases[i][2].startsWith("-")
          ? "negative"
          : cases[i][2] === "0"
            ? "unchanged"
            : "positive";
    await expect(movement).toHaveAttribute("data-movement", state);
    if (i === 5) await expect(movement).toHaveText("Unavailable");
    observed.push({
      name: cases[i][0],
      identity: kind,
      movement: state,
      identityColour: await chip.evaluate((e) => getComputedStyle(e).color),
      movementColour: await movement.evaluate((e) => getComputedStyle(e).color),
    });
  }
  if (
    observed[0].movementColour !== observed[2].movementColour ||
    observed[1].movementColour !== observed[3].movementColour
  )
    throw Error("Movement incorrectly depends on Yes/No");
  await p.screenshot({
    path: dir + "/controlled-outcome-movement-matrix.png",
    fullPage: true,
  });
  await p.goto(base + "/markets?view=signals");
  await expect(p.locator(".signal-card")).toHaveCount(4);
  for (let i = 0; i < 4; i++) {
    const card = p
      .locator(".signal-card")
      .filter({
        has: p.getByRole("heading", {
          name: "Controlled " + markets[i].name + " evaluation",
          exact: true,
        }),
      });
    const outcome = card.locator(".signal-market [data-outcome]");
    await expect(outcome).toHaveAttribute("data-outcome", i < 2 ? "yes" : "no");
    const performance = card.locator("p.micro .financial-movement");
    await expect(performance).toHaveAttribute(
      "data-movement",
      i % 2 === 0 ? "positive" : "negative",
    );
  }
  const signalAudit = await new AxeBuilder({ page: p })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  if (signalAudit.violations.length)
    throw Error(
      JSON.stringify(
        signalAudit.violations.map((v) => ({
          id: v.id,
          nodes: v.nodes.map((n) => n.target),
        })),
      ),
    );
  await p.screenshot({
    path: dir + "/controlled-signal-evaluations.png",
    fullPage: true,
  });
  await p.unrouteAll({ behavior: "wait" });
  // Reverse metadata orientation: side zero is No. Price/book maths are real fixtures.
  const metadata = await (
    await p.request.get(base + "/api/markets?network=mainnet")
  ).json();
  metadata.data = metadata.data.map((m) =>
    m.id === "62958" ? { ...m, sides: ["No", "Yes"] } : m,
  );
  await p.route("**/api/markets?*", (r) => r.fulfill({ json: metadata }));
  await p.goto(base + "/markets/62958");
  await expect(
    p.getByRole("button", { name: "No Side 0", exact: true }),
  ).toHaveAttribute("data-outcome", "no");
  const colours = async () => ({
    bid: await p
      .locator(".book-tables .bid")
      .first()
      .evaluate((e) => getComputedStyle(e).color),
    ask: await p
      .locator(".book-tables .ask")
      .first()
      .evaluate((e) => getComputedStyle(e).color),
  });
  const noBook = await colours();
  await p.getByRole("button", { name: "Yes Side 1", exact: true }).click();
  await expect(p.locator(".book-tables")).toContainText("#629581");
  const yesBook = await colours();
  if (JSON.stringify(noBook) !== JSON.stringify(yesBook))
    throw Error("Selecting No reversed bid/ask colours");
  await p.unrouteAll({ behavior: "wait" });
  const a11y = [],
    screens = [];
  for (const width of [1440, 390]) {
    await p.setViewportSize({ width, height: 1000 });
    for (const [name, path] of [
      ["markets", "/markets"],
      ["terminal", "/markets/62958"],
      ["signals", "/markets?view=signals"],
      ["liquidity", "/liquidity"],
      ["portfolio", "/portfolio"],
    ]) {
      await p.goto(base + path);
      if (name === "portfolio") {
        await p.getByText("Explore captured account").click();
        await p.locator("td").filter({ hasText: "+14750" }).first().waitFor();
      }
      if (name === "markets")
        await expect(p.locator(".discovery-grid").last()).toBeVisible();
      if (name === "terminal")
        await expect(p.locator(".book-tables")).toBeVisible();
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
      if (
        await p.evaluate(
          () => document.documentElement.scrollWidth > innerWidth,
        )
      )
        throw Error("Overflow " + name + width);
      await p.screenshot({
        path: `${dir}/${name}-${width}.png`,
        fullPage: true,
        animations: "disabled",
      });
      screens.push({ name, width });
    }
  }
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  await fs.writeFile(
    dir + "/results.json",
    JSON.stringify(
      {
        verified: true,
        controlledCases: observed,
        bookColours: { noBook, yesBook },
        a11y,
        screens,
        pageErrors: errors,
        financialWrites: writes,
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    "Metadata outcome identity, independent signed movement, bid/ask invariance, desktop/mobile and colour accessibility passed.",
  );
} finally {
  await b.close();
}
