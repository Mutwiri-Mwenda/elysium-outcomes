const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
import fsArtifacts from "node:fs/promises";
const artifactDir = process.env.ARTIFACT_DIR || ".playwright-artifacts";
await fsArtifacts.mkdir(artifactDir + "/references", { recursive: true });
import { chromium } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import fs from "node:fs/promises";
const browser = await chromium.launch({ channel: "chrome" });
const context = await browser.newContext({
  viewport: { width: 1440, height: 1000 },
});
const page = await context.newPage();
const results = [];
for (const path of [
  "/",
  "/markets",
  "/markets/62958",
  "/portfolio",
  "/protocol-status",
  "/testnet-trading",
]) {
  await page.goto(baseURL + path);
  await page.waitForTimeout(2000);
  if (path === "/portfolio") {
    await page.getByText("Explore captured account").click();
    await page.locator("td").filter({ hasText: "+14750" }).first().waitFor();
  }
  const audit = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  results.push({ path, violations: audit.violations });
}
await page.goto(baseURL + "/");
await page
  .getByRole("navigation", { name: "Footer" })
  .getByRole("link", { name: "Protocol", exact: true })
  .click();
await page.getByRole("heading", { name: "Protocol status." }).waitFor();
await page.goto(baseURL + "/");
await page.setViewportSize({ width: 390, height: 844 });
await page.getByRole("button", { name: "Open navigation" }).click();
await page
  .getByRole("navigation", { name: "Primary" })
  .getByRole("link", { name: "Portfolio" })
  .click();
await page.getByRole("heading", { name: "Portfolio." }).waitFor();
await fs.writeFile(
  artifactDir + "/accessibility.json",
  JSON.stringify(results, null, 2),
);
console.log(results.map((r) => [r.path, r.violations.map((v) => v.id)]));
await browser.close();
if (results.some((result) => result.violations.length))
  throw new Error("Accessibility verification reported violations");
