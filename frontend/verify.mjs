const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
import fsArtifacts from "node:fs/promises";
const artifactDir = process.env.ARTIFACT_DIR || ".playwright-artifacts";
await fsArtifacts.mkdir(artifactDir + "/references", { recursive: true });
import { chromium } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
const root = artifactDir;
const browser = await chromium.launch({ channel: "chrome" });
const errors = [];
const measures = [];
for (const width of [375, 390, 768, 1024, 1440, 1920]) {
  const page = await browser.newPage({
    viewport: { width, height: 1000 },
    reducedMotion: "reduce",
  });
  page.on("pageerror", (e) => errors.push(String(e)));
  for (const [name, path] of [
    ["landing", "/"],
    ["markets", "/markets"],
    ["detail", "/markets/62958"],
    ["portfolio", "/portfolio"],
  ]) {
    await page.goto(baseURL + path);
    if (name === "landing") await page.locator(".preview-outcomes").waitFor();
    if (name === "markets")
      await page.getByText("322 market definitions").waitFor();
    if (name === "detail")
      await page.getByText("0.548685", { exact: true }).waitFor();
    if (name === "portfolio") {
      await page.getByText("Explore captured account").click();
      await page.locator("td").filter({ hasText: "+14750" }).first().waitFor();
    }
    await page.screenshot({
      path: `${root}/${name}-${width}.png`,
      fullPage: true,
    });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    );
    measures.push({
      width,
      name,
      overflow,
      navigation: await page.evaluate(() =>
        performance.getEntriesByType("navigation")[0].toJSON(),
      ),
    });
    if (overflow) errors.push(`overflow ${name} ${width}`);
  }
  await page.close();
}
const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
const page = await context.newPage();
await page.goto(baseURL + "/markets");
await page.getByLabel("Search markets").fill("zzzznoresult");
await page.getByText("No markets match your search.").waitFor();
await page.screenshot({ path: `${root}/empty.png` });
await page.route("**/api/markets?*", (route) =>
  route.fulfill({ status: 502, body: "{}" }),
);
await page.reload();
await page.getByText("We couldn’t retrieve this observation.").waitFor();
await page.screenshot({ path: `${root}/error.png` });
await page.unroute("**/api/markets?*");
const markets = Promise.withResolvers();
await page.route("**/api/markets?*", async (route) => {
  await markets.promise;
  await route.continue();
});
await page.goto(baseURL + "/markets");
const loading = page
  .getByRole("status")
  .filter({ hasText: "Loading observations" });
await loading.waitFor();
await page.screenshot({ path: `${root}/loading.png` });
const audit = await new AxeBuilder({ page })
  .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
  .analyze();
for (const violation of audit.violations)
  errors.push(`Loading markets: ${violation.id} ${violation.help}`);
markets.resolve();
await loading.waitFor({ state: "detached" });
await page.getByText("322 market definitions").waitFor();
await context.close();
await browser.close();
await import("node:fs/promises").then((fs) =>
  fs.writeFile(
    `${root}/browser-results.json`,
    JSON.stringify({ errors, measures }, null, 2),
  ),
);
console.log(JSON.stringify({ errors, views: measures.length }));
if (errors.length) throw new Error("Responsive browser verification failed");
