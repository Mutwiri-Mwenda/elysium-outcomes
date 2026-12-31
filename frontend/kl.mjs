import { chromium, expect } from "@playwright/test";
const browser = await chromium.launch({ channel: "chrome" });
const base = "http://127.0.0.1:3106";
const errors = [];
try {
  for (const width of [390, 1440]) {
    const page = await browser.newPage({ viewport: { width, height: 960 } });
    page.on("pageerror", (e) => errors.push(String(e)));
    page.on("console", (m) => {
      if (m.type() === "error" && m.text().includes("Content Security Policy"))
        errors.push(m.text());
    });
    for (const path of [
      "markets",
      "portfolio",
      "protocol-status",
      "liquidity",
    ]) {
      const res = await page.goto(base + "/" + path);
      expect(res.status()).toBe(200);
      expect(res.headers()["content-security-policy"]).toContain(
        "frame-ancestors",
      );
      await page.locator("h1").first().waitFor();
      if (path === "protocol-status")
        await page.getByText(/Fallback reason/).waitFor();
      if (path === "markets")
        await page
          .locator('a[href^="/markets/"]')
          .first()
          .waitFor({ timeout: 20000 });
      await page.screenshot({
        path: "experiments/track-kl/" + path + width + ".png",
      });
    }
  }
  console.log(JSON.stringify(errors));
  expect(errors).toEqual([]);
} finally {
  await browser.close();
}
