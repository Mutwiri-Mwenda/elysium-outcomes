import { chromium, expect } from "@playwright/test";
import { pathToFileURL } from "node:url";
// A fulfilled transport can outlive AbortController cancellation. Model that
// completion race explicitly, without invoking an external AI provider.
export async function verifyResearchInvalidation(page) {
  await page.evaluate(() => {
    window.__ghiOriginalFetch = window.fetch;
    window.fetch = (input, options) => {
      const url = String(input);
      if (!url.startsWith("/api/research?"))
        return window.__ghiOriginalFetch(input, options);
      const network = new URL(url, location.origin).searchParams.get("network");
      return new Promise((resolve) =>
        setTimeout(
          () =>
            resolve(
              new Response(
                JSON.stringify({
                  network,
                  mode: "deterministic",
                  summary: "CANCELLED RESEARCH RESPONSE",
                  findings: [],
                  analysis: "",
                  providerStatus: "controlled delayed transport",
                  tools: [],
                  limitations: [],
                  execution: "disabled",
                }),
                {
                  status: 200,
                  headers: { "Content-Type": "application/json" },
                },
              ),
            ),
          1500,
        ),
      );
    };
  });
  await page
    .getByLabel("Ask Kataret question")
    .fill("Delayed read-only request");
  await page.getByRole("button", { name: "Research →", exact: true }).click();
  const network = await page.getByLabel("Source network").inputValue();
  await page
    .getByLabel("Source network")
    .selectOption(network === "mainnet" ? "testnet" : "mainnet");
  await page.waitForTimeout(1700);
  await expect(page.getByLabel("Research results")).toHaveCount(0);
  await expect(page.locator("main")).not.toContainText(
    "CANCELLED RESEARCH RESPONSE",
  );
  await page.getByRole("button", { name: "Research →", exact: true }).click();
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(1700);
  await expect(page.getByLabel("Research results")).toHaveCount(0);
  await expect(page.locator("main")).not.toContainText(
    "CANCELLED RESEARCH RESPONSE",
  );
  await page.evaluate(() => {
    window.fetch = window.__ghiOriginalFetch;
    delete window.__ghiOriginalFetch;
  });
}
if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    const page = await browser.newPage();
    await page.goto(
      (process.env.BASE_URL || "http://127.0.0.1:3000") +
        "/markets?view=signals",
    );
    await verifyResearchInvalidation(page);
    console.log(
      "Late research responses ignored after network changes and cancellation.",
    );
  } finally {
    await browser.close();
  }
}
