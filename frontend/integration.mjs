import { chromium, expect } from "@playwright/test";
const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
const browser = await chromium.launch({ channel: "chrome" });
const market = (id, category, sides, name = "template:binaryPrice") => ({
  id,
  category,
  sides,
  name,
  description: "perp:BTC|threshold:100000",
  groups: [],
  quote: "USDC",
});
const mainnet = [
  market("62958", "Crypto", ["template:Yes", "template:No"]),
  ...Array.from({ length: 5 }, (_, i) =>
    market(String(500 + i), "Crypto", ["Up", "Down"]),
  ),
  market("900", "Sports", ["Home", "Away"], "sports fixture"),
  market(
    "901",
    "Other",
    ["Unknown direction", "template:Maybe"],
    "template:futureMarket",
  ),
];
const testnet = [
  market(
    "62958",
    "Other",
    ["Testnet first", "Testnet second"],
    "Testnet unique market",
  ),
];
const envelope = (network, data) => ({
  network,
  mode: "fixture",
  observedAt: null,
  data,
});
try {
  const page = await browser.newPage();
  const failures = [],
    writes = [],
    external = [];
  page.on("pageerror", (e) => failures.push(String(e)));
  page.on("request", (r) => {
    if (r.method() !== "GET") writes.push(r.url());
    if (/^https?:/.test(r.url()) && new URL(r.url()).origin !== new URL(baseURL).origin)
      external.push(r.url());
  });
  const counts = { mainnet: 0, testnet: 0 };
  await page.route("**/api/markets?*", async (route) => {
    const network = new URL(route.request().url()).searchParams.get("network");
    counts[network]++;
    await route.fulfill({
      json: envelope(network, network === "mainnet" ? mainnet : testnet),
    });
  });
  await page.goto(baseURL);
  const featured = page.locator(".featured-markets");
  await expect(featured.locator(".market-row")).toHaveCount(5);
  await expect(
    featured.locator(".market-row").first().locator(".side-labels"),
  ).toHaveText("YesNo");
  await expect(
    featured.locator('[title="Protocol label: template:Yes"]'),
  ).toHaveCount(1);
  await featured.getByRole("button", { name: "Sports", exact: true }).click();
  await expect(featured.locator(".market-row")).toHaveCount(1);
  await expect(featured.locator(".market-row")).toContainText("#900");
  await featured.getByRole("button", { name: "Other", exact: true }).click();
  await expect(featured.locator(".market-row")).toContainText(
    "Unknown direction",
  );
  await expect(featured.locator(".market-row")).toContainText("template:Maybe");
  await expect(featured.getByRole("link", { name: "Data status" })).toHaveAttribute("href", "/protocol-status");
  await expect(featured.locator(".provenance")).toContainText("Historical data · mainnet");
  await expect(page.locator(".source-strip")).toHaveCount(0);
  await expect(page.locator("main")).not.toContainText("HIP-4 SDK");
  await expect(page.locator("main")).not.toContainText("under verification");
  await page.getByLabel("Source network").selectOption("testnet");
  await expect(featured.locator(".market-row")).toContainText(
    "Testnet unique market",
  );
  await expect(featured.locator(".side-labels")).toContainText("Testnet first");
  await expect(featured.locator(".provenance")).toContainText("testnet");
  await page.getByLabel("Source network").selectOption("mainnet");
  await expect(featured.locator(".market-row")).toContainText(
    "Unknown direction",
  );
  expect(counts).toEqual({ mainnet: 1, testnet: 1 }); // shared query cache remains network-qualified
  const broken = await browser.newPage();
  await broken.route("**/api/markets?*", (route) =>
    route.fulfill({ status: 502, json: { error: "unavailable" } }),
  );
  await broken.goto(baseURL);
  await expect(
    broken.locator(".featured-markets").getByRole("alert"),
  ).toBeVisible({ timeout: 15000 });
  await expect(broken.locator(".preview-card")).toContainText(
    "Market preview unavailable",
  );
  const mixed = await browser.newPage();
  await mixed.route("**/api/markets?*", (route) =>
    route.fulfill({ json: envelope("testnet", testnet) }),
  );
  await mixed.goto(baseURL);
  await expect(
    mixed.locator(".featured-markets").getByRole("alert"),
  ).toBeVisible({ timeout: 15000 });
  await expect(mixed.locator(".featured-markets .market-row")).toHaveCount(0);
  expect(failures).toEqual([]);
  expect(external).toEqual([]);
  expect(writes).toEqual([]);
  console.log(
    "Featured filters before truncation, exact display aliases, original/unknown labels, network/cache isolation, failure handling, historical provenance and zero direct-provider/writes passed.",
  );
} finally {
  await browser.close();
}
