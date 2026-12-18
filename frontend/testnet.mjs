import { chromium, expect } from "@playwright/test";
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
const owner = "0x688cba22ff1d23caf9d885f1b14ac19adef2af52";
const id = "0x1234567890abcdef1234567890abcdef";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const locked = await browser.newPage();
  await locked.addInitScript(() => {
    window.__calls = [];
    window.ethereum = {
      request: async ({ method }) => {
        window.__calls.push(method);
        throw Error("No real wallet calls");
      },
    };
  });
  await locked.goto(base + "/testnet-trading");
  await expect(
    locked.getByText(
      "Awaiting your explicit testnet approval. Signing and submission are locked.",
    ),
  ).toBeVisible();
  await expect(
    locked.getByRole("button", { name: "Sign order", exact: true }),
  ).toBeDisabled();
  await expect(
    locked.getByRole("button", { name: "Prepare bounded testnet order" }),
  ).toBeDisabled();
  expect(await locked.evaluate(() => window.__calls)).toEqual([]);
  const page = await browser.newPage();
  const writes = [],
    rpc = [];
  let state = "awaiting_authorization";
  const now = Date.now();
  const plan = {
    id: "hip4-first-20261217",
    approved: true,
    owner,
    network: "testnet",
    outcome: "11074",
    side: 1,
    price: "0.1",
    quantity: "100",
    maxNotional: "10",
    startsAt: new Date(now - 1000).toISOString(),
    endsAt: new Date(now + 600000).toISOString(),
  };
  const record = () => ({
    mode: "testnet_native",
    state,
    filled: state === "cancelled" ? "20" : "0",
    orderId: ["open", "cancellation_pending", "cancelled"].includes(state)
      ? "9007199254740993"
      : "",
    intent: {
      nativeAuthorization: {
        nonce: String(now),
        expiresAfter: String(now + 120000),
        actionHash: "0x" + "1".repeat(64),
        digest: "0x" + "2".repeat(64),
      },
      approvalId: plan.id,
      binding: {
        provider: "hyperliquid",
        network: "testnet",
        owner,
        signer: owner,
        outcomeId: "11074",
        side: 1,
        assetId: "100110741",
        clientOrderId: id,
      },
      direction: "buy",
      timeInForce: "Alo",
      price: "0.1",
      quantity: "100",
      expiresAt: new Date(now + 120000).toISOString(),
    },
  });
  const review = (cancel = false) => ({
    approvalId: plan.id,
    record: {
      ...record(),
      ...(cancel
        ? {
            preparedCancellation: {
              nonce: String(now + 1),
              expiresAfter: String(now + 120000),
              actionHash: "0x" + "1".repeat(64),
              digest: "0x" + "2".repeat(64),
            },
          }
        : {}),
    },
    preview: {
      provider: "hyperliquid",
      network: "testnet",
      owner,
      signer: owner,
      purpose: cancel ? "cancel" : "order",
      action: cancel
        ? { type: "cancelByCloid", cancels: [{ asset: 100110741, cloid: id }] }
        : {
            type: "order",
            orders: [
              {
                a: 100110741,
                b: true,
                p: "0.1",
                s: "100",
                r: false,
                t: { limit: { tif: "Alo" } },
                c: id,
              },
            ],
            grouping: "na",
          },
      actionHash: "0x" + "1".repeat(64),
      digest: "0x" + "2".repeat(64),
      nonce: String(now + (cancel ? 1 : 0)),
      expiresAfter: String(now + 120000),
      liveEnabled: true,
      typedData: {
        domain: {
          name: "Exchange",
          version: "1",
          chainId: 1337,
          verifyingContract: "0x0000000000000000000000000000000000000000",
        },
        primaryType: "Agent",
        types: {
          Agent: [
            { name: "source", type: "string" },
            { name: "connectionId", type: "bytes32" },
          ],
          EIP712Domain: [
            { name: "name", type: "string" },
            { name: "version", type: "string" },
            { name: "chainId", type: "uint256" },
            { name: "verifyingContract", type: "address" },
          ],
        },
        message: { source: "b", connectionId: "0x" + "1".repeat(64) },
      },
    },
  });
  await page.addInitScript((owner) => {
    window.__rpc = [];
    window.__refuse = false;
    window.ethereum = {
      request: async ({ method, params }) => {
        window.__rpc.push({ method, params });
        if (method === "eth_requestAccounts" || method === "eth_accounts")
          return [owner];
        if (method === "eth_signTypedData_v4") {
          if (window.__refuse) throw { code: 4901 };
          return "0x" + "1".repeat(128) + "1b";
        }
        throw Error("Forbidden wallet method");
      },
    };
  }, owner);
  await page.route("**/api/testnet/**", async (route) => {
    const path = new URL(route.request().url()).pathname.split("/").pop();
    if (route.request().method() === "GET") {
      await route.fulfill({
        json: {
          plan,
          csrfToken: "mock-only-session",
          records: [],
          mainnetEnabled: false,
          rules: {
            tick: "0.00001",
            lot: "1",
            minimumNotional: "1",
            buyFee: "0",
            builderFee: "0",
          },
        },
      });
      return;
    }
    const input = route.request().postDataJSON();
    writes.push({ path, input });
    if (path !== "prepare") expect(input.id).toBe(id);
    let body;
    if (path === "prepare") {
      body = review();
    } else if (path === "authorize") {
      state = "authorized";
      body = review();
    } else if (path === "submit") {
      state = "open";
      body = record();
    } else if (path === "prepare-cancel") {
      body = review(true);
    } else if (path === "cancel") {
      state = "cancellation_pending";
      body = record();
    } else if (path === "reconcile") {
      state = "cancelled";
      body = record();
    } else throw Error("Unexpected native route");
    await route.fulfill({ json: body });
  });
  await page.goto(base + "/testnet-trading");
  await page.getByRole("button", { name: "Use testnet" }).click();
  await page
    .getByRole("button", { name: "Connect wallet", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: `Disconnect wallet ${owner}` }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Prepare bounded testnet order" })
    .click();
  await expect(page.getByLabel("Native authorization review")).toContainText(
    id,
  );
  await page.evaluate(() => (window.__refuse = true));
  await page.getByRole("button", { name: "Sign order", exact: true }).click();
  await expect(
    page.getByRole("alert").filter({ hasText: "Phantom could not sign" }),
  ).toBeVisible();
  expect(writes.map((x) => x.path)).toEqual(["prepare"]);
  await page.evaluate(() => (window.__refuse = false));
  await page.getByRole("button", { name: "Sign order", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Submit signed order" }),
  ).toBeEnabled();
  expect(writes.map((x) => x.path)).toEqual(["prepare", "authorize"]);
  await page.getByRole("button", { name: "Submit signed order" }).click();
  await expect(page.getByText("State: open", { exact: false })).toBeVisible();
  await page.getByRole("button", { name: "Prepare cancellation" }).click();
  await page
    .getByRole("button", { name: "Sign cancellation", exact: true })
    .click();
  await page.getByRole("button", { name: "Submit cancellation" }).click();
  await expect(
    page.getByText("State: cancellation_pending", { exact: false }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Reconcile original order" }).click();
  await expect(
    page.getByText("State: cancelled · Filled: 20", { exact: false }),
  ).toBeVisible();
  const methods = await page.evaluate(() => window.__rpc.map((x) => x.method));
  expect(
    methods.every((x) =>
      ["eth_requestAccounts", "eth_accounts", "eth_signTypedData_v4"].includes(
        x,
      ),
    ),
  ).toBe(true);
  expect(writes.map((x) => x.path)).toEqual([
    "prepare",
    "authorize",
    "submit",
    "prepare-cancel",
    "cancel",
    "reconcile",
  ]);
  for (const width of [390, 1440]) {
    await locked.setViewportSize({ width, height: 1000 });
    await locked.goto(base + "/testnet-trading");
    await expect(
      locked.getByRole("heading", { name: "Testnet trading." }),
    ).toBeVisible();
    expect(
      await locked.evaluate(
        () => document.documentElement.scrollWidth > innerWidth,
      ),
    ).toBe(false);
  }
  console.log(
    "Closed approval gate plus MOCKED native wallet signing/order/cancel/reconciliation, Phantom refusal, immutable client identity and racing fills passed. No real signatures or exchange requests.",
  );
} finally {
  await browser.close();
}
