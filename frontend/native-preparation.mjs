import { chromium, expect } from "@playwright/test";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage();
  const writes = [],
    errors = [];
  await page.addInitScript(() => {
    window.__signatures = 0;
    window.ethereum = {
      request: () => {
        window.__signatures++;
        throw new Error("Signing disabled");
      },
    };
  });
  page.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  page.on("pageerror", (e) => errors.push(String(e)));
  await page.goto(
    (process.env.BASE_URL || "http://127.0.0.1:3000") + "/markets/62958",
  );
  const draft = page.getByLabel("Offline order preparation");
  await expect(draft).toBeVisible();
  await page.getByLabel("Limit price", { exact: true }).fill("0.1");
  await page
    .getByLabel("Exact quantity", { exact: true })
    .fill("9007199254740993");
  await expect(page.getByTestId("draft-notional")).toHaveText(
    "900719925474099.3",
  );
  await draft.getByRole("button", { name: "Preview authorization" }).click();
  await expect(page.getByLabel("Authorization preview")).toContainText(
    "100629580 / 0",
  );
  await page.getByLabel("Direction", { exact: true }).selectOption("sell");
  await expect(page.getByLabel("Authorization preview")).toHaveCount(0);
  await draft.getByRole("button", { name: "Preview authorization" }).click();
  await expect(page.getByLabel("Authorization preview")).toContainText(
    "sell 9007199254740993",
  );
  await page.getByLabel("Limit price", { exact: true }).fill("1e-1");
  await expect(
    draft.getByRole("button", { name: "Preview authorization" }),
  ).toBeDisabled();
  await expect(page.getByLabel("Authorization preview")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: /Trading unavailable/ }),
  ).toBeDisabled();
  expect(await page.evaluate(() => window.__signatures)).toBe(0);
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
  console.log(
    "Exact offline drafts, immutable network/side preview, invalid input and zero signatures/writes passed.",
  );
} finally {
  await browser.close();
}
