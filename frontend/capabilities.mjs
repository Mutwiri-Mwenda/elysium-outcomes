import { chromium, expect } from "@playwright/test";

const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const context = await browser.newContext();
  await context.addInitScript(() => {
    window.__walletRequests = 0;
    window.ethereum = {
      request: () => {
        window.__walletRequests++;
        throw new Error("Signing is disabled");
      },
    };
  });
  const page = await context.newPage();
  const errors = [];
  const writes = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  page.on("request", (request) => {
    if (request.url().includes("/api/") && request.method() !== "GET")
      writes.push(request.url());
  });
  await page.goto(baseURL + "/markets/62958");
  await expect(
    page.getByRole("button", { name: /Trading unavailable/ }),
  ).toBeDisabled();
  const disclosure = page.getByLabel("Execution availability");
  await expect(disclosure.getByRole("link", {name: "View trading status"})).toHaveAttribute("href", "/protocol-status");
  await expect(disclosure).toContainText("Trading unavailable");
  await expect(page.locator(".source-strip")).toContainText(
    "Historical data",
  );
  await expect(page.locator(".provenance").first()).toContainText(
    "Historical; current freshness unverified",
  );

  const capability = await (
    await page.request.get(baseURL + "/api/capabilities?network=mainnet")
  ).json();
  expect(capability.data.network).toBe("mainnet");
  expect(
    capability.data.operations.find((op) => op.operation === "builderFees")
      .hyperliquidStatus,
  ).toBe("Unverified");
  expect(
    capability.data.operations.find((op) => op.operation === "orderSubmission")
      .enabled,
  ).toBe(false);

  await page.getByLabel("Source network").selectOption("testnet");
  await page.goto(baseURL + "/markets");
  await expect(page.locator(".source-strip")).toContainText("testnet");
  const testnet = await (
    await page.request.get(baseURL + "/api/capabilities?network=testnet")
  ).json();
  expect(testnet.data.network).toBe("testnet");
  expect(
    testnet.data.operations.find((op) => op.operation === "builderFees")
      .enabled,
  ).toBe(false);

  // A new browser context has no cached policy. Capability failure cannot
  // expose authorization controls or make the disabled button actionable.
  const failed = await browser.newPage();
  await failed.route("**/api/capabilities?*", (route) =>
    route.fulfill({ status: 503, body: '{"error":"unavailable"}' }),
  );
  await failed.goto(baseURL + "/markets/62958");
  await expect(failed.getByLabel("Execution availability")).toContainText(
    "Trading status unavailable",
    { timeout: 15000 },
  );
  await expect(
    failed.getByRole("button", { name: /Trading unavailable/ }),
  ).toBeDisabled();
  expect(await page.evaluate(() => window.__walletRequests)).toBe(0);
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
  const mixed = await browser.newPage();
  await mixed.route("**/api/markets?network=mainnet", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.network = "testnet";
    await route.fulfill({ response, json: body });
  });
  await mixed.goto(baseURL + "/markets");
  await expect(
    mixed
      .getByRole("alert")
      .filter({ hasText: "We couldn’t retrieve this observation" }),
  ).toContainText("We couldn’t retrieve this observation", { timeout: 15000 });
  console.log(
    "Capability networks, source disclosure, failed-policy disablement, zero wallet requests and zero writes passed.",
  );
} finally {
  await browser.close();
}
