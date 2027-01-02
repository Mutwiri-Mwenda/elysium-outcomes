import { chromium, expect } from "@playwright/test";
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage({
    viewport: { width: 1280, height: 1000 },
  });
  const errors = [],
    writes = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  await page.goto(base + "/markets/62958");
  const chart = page.getByLabel("Historical probability chart");
  await expect(chart).toContainText("No probability history yet");
  await chart.getByRole("button", { name: "7D", exact: true }).click();
  await expect(
    chart.getByRole("button", { name: "7D", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await chart
    .getByRole("button", { name: "Native traded prices", exact: true })
    .click();
  await expect(chart).toContainText(
    "No native trade candles returned for this window.",
  );
  const ask = page.getByRole("button", { name: /Use ask price/ }).first();
  const price = (await ask.textContent()).trim();
  await ask.click();
  await expect(page.getByLabel("Limit price", { exact: true })).toHaveValue(
    price,
  );
  await page.getByLabel("Exact quantity", { exact: true }).fill("10");
  await page.getByLabel("Time in force").selectOption("Gtc");
  const draft = page.getByLabel("Offline order preparation");
  await expect(draft).toContainText("Unknown · excluded");
  await draft.getByText("Size & settlement scenarios").click();
  await draft.getByLabel("Side 0 payout fraction").fill("0.25");
  await expect(draft).toContainText("full quantity · 2.5");
  await draft.getByText("Size & settlement scenarios").click();
  await page
    .getByRole("button", { name: "Preview authorization", exact: true })
    .click();
  await expect(page.getByLabel("Authorization preview")).toContainText(
    "no signature or order will be sent",
  );
  await page.getByLabel("Quote amount", { exact: true }).fill("25");
  await expect(
    page.getByLabel("Exact quantity", { exact: true }),
  ).not.toHaveValue("10");
  await expect(page.getByLabel("Authorization preview")).toHaveCount(0);
  await page.getByLabel("Direction", { exact: true }).selectOption("sell");
  await expect(
    page.getByRole("button", { name: "Trading unavailable", exact: true }),
  ).toBeDisabled();
  await page.getByRole("button", { name: /No.*Side 1/ }).click();
  await expect(page.getByLabel("Exact quantity", { exact: true })).toHaveValue(
    "",
  );
  await expect(page.getByLabel("Limit price", { exact: true })).toHaveValue("");
  await page.getByRole("button", { name: /Yes.*Side 0/ }).click();
  await expect(page.getByLabel("Limit price", { exact: true })).toHaveValue("");
  await page.getByRole("button", { name: "Watch side", exact: true }).click();
  await page.getByRole("link", { name: "Compare watchlist" }).click();
  const list = page.getByRole("region", { name: "Watchlist" });
  await list.getByLabel("Price threshold").fill("0.5");
  await expect(list.getByRole("status")).toHaveText("Alert paused");
  await page.reload();
  await expect(list.getByLabel("Price threshold")).toHaveValue("0.5");
  await list.getByRole("button", { name: "Remove side" }).click();
  await expect(list).toHaveCount(0);
  if (errors.length || writes.length)
    throw Error(JSON.stringify({ errors, writes }));
  console.log(
    "Empty/native-unavailable charts, timeframe selection, book-to-limit input, exact quote/share drafts and disabled execution passed.",
  );
} finally {
  await browser.close();
}
