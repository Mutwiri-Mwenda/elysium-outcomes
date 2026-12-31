import { chromium } from "@playwright/test";
import fs from "node:fs/promises";
const dir = process.env.ARTIFACT_DIR || "../experiments/typography";
await fs.mkdir(dir, { recursive: true });
const browser = await chromium.launch({ channel: "chrome" });
try {
  for (const [name, url] of [
    ["polymarket", "https://polymarket.com"],
    ["hyperliquid", "https://app.hyperliquid.xyz"],
  ]) {
    const page = await browser.newPage({
      viewport: { width: 1440, height: 1000 },
    });
    await page.goto(url, { waitUntil: "domcontentloaded", timeout: 60000 });
    await page.waitForTimeout(12000);
    await page.evaluate(() => document.fonts.ready);
    const samples = await page.evaluate(() =>
      Array.from(document.querySelectorAll("body *"))
        .filter(
          (e) =>
            e.children.length === 0 &&
            e.textContent.trim() &&
            e.getBoundingClientRect().width > 0 &&
            e.getBoundingClientRect().height > 0,
        )
        .slice(0, 220)
        .map((e) => {
          const s = getComputedStyle(e);
          return {
            tag: e.tagName,
            text: e.textContent.trim().slice(0, 70),
            family: s.fontFamily,
            size: s.fontSize,
            weight: s.fontWeight,
            lineHeight: s.lineHeight,
            spacing: s.letterSpacing,
            numeric: s.fontVariantNumeric,
            features: s.fontFeatureSettings,
            transform: s.textTransform,
          };
        }),
    );
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("DOM.enable");
    await cdp.send("CSS.enable");
    const { root } = await cdp.send("DOM.getDocument");
    await page.evaluate(() => {
      const e = Array.from(document.querySelectorAll("body *")).find(
        (e) =>
          e.children.length === 0 &&
          e.textContent.trim() &&
          e.getBoundingClientRect().width > 0,
      );
      e?.setAttribute("data-font-audit", "target");
    });
    const { nodeId } = await cdp.send("DOM.querySelector", {
      nodeId: root.nodeId,
      selector: '[data-font-audit="target"]',
    });
    const platform = await cdp.send("CSS.getPlatformFontsForNode", { nodeId });
    await fs.writeFile(
      `${dir}/${name}-computed.json`,
      JSON.stringify(
        { url, date: new Date().toISOString(), samples, platform },
        null,
        2,
      ),
    );
    await page.screenshot({ path: `${dir}/${name}.png` });
    await page.close();
  }
} finally {
  await browser.close();
}
