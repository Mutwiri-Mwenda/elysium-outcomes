import fsArtifacts from "node:fs/promises";
const artifactDir = process.env.ARTIFACT_DIR || ".playwright-artifacts";
await fsArtifacts.mkdir(artifactDir + "/references", { recursive: true });
import { chromium } from "@playwright/test";
const browser = await chromium.launch({ channel: "chrome", headless: true });
for (const [name, url] of [
  ["codex", "https://www.codex.io/launchpads"],
  ["omnibus", "https://omnibus.cash/"],
]) {
  for (const width of [1440, 390]) {
    const page = await browser.newPage({
      viewport: { width, height: 1000 },
      reducedMotion: "reduce",
    });
    try {
      await page.goto(url, { waitUntil: "domcontentloaded", timeout: 60000 });
      await page.waitForTimeout(3500);
      await page.screenshot({
        path: `${artifactDir}/references/${name}-${width}.png`,
        fullPage: true,
      });
      console.log(
        name,
        width,
        await page.title(),
        await page
          .locator("body")
          .innerText()
          .then((x) => x.slice(0, 500)),
      );
    } catch (e) {
      console.log(name, String(e));
    }
    await page.close();
  }
}
await browser.close();
