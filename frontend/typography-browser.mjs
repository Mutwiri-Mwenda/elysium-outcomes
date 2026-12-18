import { chromium, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import fs from "node:fs/promises";
const dir = process.env.ARTIFACT_DIR || "../experiments/typography/after",
  before = process.env.TYPOGRAPHY_BEFORE === "1",
  base = process.env.BASE_URL || "http://127.0.0.1:3000";
await fs.mkdir(dir, { recursive: true });
const b = await chromium.launch({ channel: "chrome" });
const results = [];
try {
  for (const width of [1440, 390]) {
    const context = await b.newContext({
      viewport: { width, height: 1000 },
      reducedMotion: "reduce",
    });
    const p = await context.newPage();
    for (const [name, path] of [
      ["landing", "/"],
      ["markets", "/markets"],
      ["table", "/markets?view=table"],
      ["terminal", "/markets/62958"],
      ["signals", "/markets?view=signals"],
      ["liquidity", "/liquidity"],
      ["portfolio", "/portfolio"],
      ["testnet", "/testnet-trading"],
      ["protocol", "/protocol-status"],
    ]) {
      await p.goto(base + path);
      await p.evaluate(() => document.fonts.ready);
      await p.waitForTimeout(700);
      await p.screenshot({
        path: `${dir}/${name}-${width}.png`,
        fullPage: false,
      });
      if (!before && ["markets", "terminal", "signals"].includes(name)) {
        const selector =
          name === "markets"
            ? ".binary-card"
            : name === "terminal"
              ? ".book-tables"
              : "#research-desk";
        const target = p.locator(selector).first();
        if (await target.count())
          await target.screenshot({
            path: `${dir}/${name}-detail-${width}.png`,
            animations: "disabled",
          });
      }
      const metrics = await p.evaluate(() => {
        const sample = (s) => {
          const e = document.querySelector(s);
          if (!e) return null;
          const c = getComputedStyle(e);
          return {
            family: c.fontFamily,
            size: c.fontSize,
            weight: c.fontWeight,
            lineHeight: c.lineHeight,
            spacing: c.letterSpacing,
            numeric: c.fontVariantNumeric,
          };
        };
        return {
          body: sample("body"),
          interLoaded: document.fonts.check("16px Inter"),
          editorial: sample(".hero h1 em"),
          heading: sample("main h1"),
          navigation: sample(".navigation"),
          input: sample(".order-draft input"),
          table: sample("table"),
          outcome: sample(".outcome-chip"),
          overflow: document.documentElement.scrollWidth > innerWidth,
          tiny: Array.from(document.querySelectorAll("main *"))
            .filter(
              (e) =>
                e.children.length === 0 &&
                e.textContent.trim() &&
                e.getBoundingClientRect().width > 0 &&
                parseFloat(getComputedStyle(e).fontSize) < 13,
            )
            .slice(0, 20)
            .map((e) => ({
              text: e.textContent.slice(0, 45),
              class: e.className,
              size: getComputedStyle(e).fontSize,
            })),
        };
      });
      if (!before) {
        expect(metrics.overflow, `${name}/${width} overflow`).toBe(false);
        expect(metrics.body.family).toContain("Inter");
        expect(metrics.interLoaded).toBe(true);
        if (name === "landing")
          expect(metrics.editorial.family).toContain("Instrument Serif");
        expect(metrics.tiny, `${name}/${width} tiny labels`).toEqual([]);
        const a = await new AxeBuilder({ page: p })
          .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
          .analyze();
        expect(a.violations, `${name}/${width} accessibility`).toEqual([]);
      }
      results.push({ name, width, metrics });
    }
    await context.close();
  }
  await fs.writeFile(dir + "/results.json", JSON.stringify(results, null, 2));
  console.log(
    `Typography ${before ? "baseline" : "readability and accessibility"} verified: ${results.length} views`,
  );
} finally {
  await b.close();
}
