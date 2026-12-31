import { chromium, expect } from "@playwright/test";
import fs from "node:fs/promises";
const base = process.env.BASE_URL || "http://127.0.0.1:3105";
const dir = process.env.ARTIFACT_DIR || "../experiments/track-j/status-browser";
await fs.mkdir(dir, { recursive: true });
const browser = await chromium.launch({ channel: "chrome" });
const errors = [];
try {
  for (const width of [390, 1440]) {
    const page = await browser.newPage({
      viewport: { width, height: 1000 },
      reducedMotion: "reduce",
    });
    page.on("pageerror", (e) => errors.push(String(e)));
    await page.goto(base + "/protocol-status");
    await expect(
      page.getByRole("heading", { name: "Elysium verification" }),
    ).toBeVisible();
    await expect(
      page.getByText(/Historical RPC connectivity observation/),
    ).toBeVisible();
    await expect(page.getByText(/Fallback reason:/)).toBeVisible();
    await page.screenshot({
      path: `${dir}/protocol-status-${width}.png`,
      fullPage: true,
    });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth > innerWidth,
      ),
    ).toBe(false);
    for (const network of ["mainnet", "testnet"]) {
      const response = await page.request.get(
        `${base}/api/capabilities?network=${network}`,
      );
      const c = await response.json();
      expect(c.data.network).toBe(network);
      expect(c.data.native.chainId).toBe(network === "mainnet" ? 99901 : 99801);
      expect(c.data.execution).toBe("disabled");
      expect(
        c.data.operations
          .filter((x) => x.enabled)
          .every((x) => x.provider === "hyperliquid"),
      ).toBe(true);
    }
    await page.close();
  }
  expect(errors).toEqual([]);
  await fs.writeFile(
    dir + "/result.json",
    JSON.stringify({ errors, passed: true }, null, 2),
  );
} finally {
  await browser.close();
}
