import { chromium, expect } from "@playwright/test";
import fs from "node:fs/promises";
const base = process.env.BASE_URL || "http://127.0.0.1:3000";
// Public deterministic reference-vector account; used exclusively by a mocked wallet.
const owner = "0x1a642f0e3c3af545e7acbd38b07251b3990914f1";
const other = "0x2222222222222222222222222222222222222222";
const browser = await chromium.launch({ channel: "chrome" });
try {
  const page = await browser.newPage();
  const writes = [],
    errors = [];
  page.on("request", (r) => {
    if (r.url().includes("/api/") && r.method() !== "GET") writes.push(r.url());
  });
  page.on("pageerror", (e) => errors.push(String(e)));
  await page.addInitScript(
    ({ owner }) => {
      window.__calls = [];
      window.__mode = "ok";
      const listeners = {};
      const provider = {
        request: async ({ method }) => {
          window.__calls.push(method);
          if (method !== "eth_requestAccounts")
            throw Error("Forbidden wallet RPC");
          if (window.__mode === "reject") throw { code: 4001 };
          if (window.__mode === "late")
            return new Promise((r) => (window.__resolve = r));
          if (window.__mode === "invalid") return ["not-an-evm-account"];
          return [owner];
        },
        on: (e, f) => (listeners[e] ??= []).push(f),
        removeListener: (e, f) => {
          listeners[e] = (listeners[e] || []).filter((x) => x !== f);
        },
      };
      window.__emit = (e, v) => {
        for (const f of [...(listeners[e] || [])]) f(v);
      };
      window.ethereum = provider;
    },
    { owner },
  );
  await page.goto(base + "/markets/62958");
  await expect(page.getByLabel("Offline order preparation")).toBeVisible();
  expect(await page.evaluate(() => window.__calls)).toEqual([]);
  await page
    .getByRole("button", { name: "Connect wallet", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: `Disconnect wallet ${owner}` }),
  ).toBeVisible();
  const review = async () => {
    await page.getByLabel("Limit price", { exact: true }).fill("0.1000");
    await page.getByLabel("Exact quantity", { exact: true }).fill("20");
    await page.getByRole("button", { name: "Preview authorization" }).click();
  };
  await review();
  await expect(page.getByLabel("Authorization preview")).toContainText(owner);
  const downloadPromise = page.waitForEvent("download");
  await page.getByRole("button", { name: "Save draft" }).click();
  const download = await downloadPromise;
  const exported = JSON.parse(await fs.readFile(await download.path(), "utf8"));
  expect(exported.owner).toBe(owner);
  expect(exported.network).toBe("mainnet");
  expect(exported.executable).toBe(false);
  const action = JSON.parse(exported.nativeActionJSON);
  expect(action.orders[0].p).toBe("0.1");
  expect(action.orders[0].s).toBe("20");
  expect(action.orders[0].a).toBe(100629580);
  expect(exported).not.toHaveProperty("nonce");
  expect(exported).not.toHaveProperty("signature");
  await page.evaluate(
    (other) => window.__emit("accountsChanged", [other]),
    other,
  );
  await expect(page.getByLabel("Authorization preview")).toHaveCount(0);
  await expect(page.getByLabel("Exact quantity", { exact: true })).toHaveValue(
    "",
  );
  await review();
  await expect(page.getByLabel("Authorization preview")).toContainText(other);
  await page.evaluate(() => window.__emit("chainChanged", "0x1"));
  await expect(page.getByLabel("Authorization preview")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Connect wallet", exact: true }),
  ).toBeVisible();
  await page.evaluate(() => (window.__mode = "reject"));
  await page
    .getByRole("button", { name: "Connect wallet", exact: true })
    .click();
  await expect(page.locator(".wallet-error[role=alert]")).toContainText(
    "Wallet connection declined",
  );
  await page.evaluate(() => (window.__mode = "invalid"));
  await page
    .getByRole("button", { name: "Connect wallet", exact: true })
    .click();
  await expect(page.locator(".wallet-error[role=alert]")).toContainText(
    "Could not connect",
  );
  await page.evaluate(() => (window.__mode = "late"));
  await page
    .getByRole("button", { name: "Connect wallet", exact: true })
    .click();
  await page.getByRole("button", { name: "Cancel connection" }).click();
  await page.evaluate((owner) => window.__resolve([owner]), owner);
  await expect(
    page.getByRole("button", { name: "Connect wallet", exact: true }),
  ).toBeVisible();
  await page.evaluate(() => (window.__mode = "ok"));
  await page
    .getByRole("button", { name: "Connect wallet", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: `Disconnect wallet ${owner}` }),
  ).toBeVisible();
  await page.evaluate(() => window.__emit("accountsChanged", []));
  await expect(
    page.getByRole("button", { name: "Connect wallet", exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(() =>
      window.__calls.every((x) => x === "eth_requestAccounts"),
    ),
  ).toBe(true);
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
  const landing = await browser.newPage();
  await landing.goto(base);
  const protocol = landing
    .getByRole("navigation", { name: "Primary" })
    .getByRole("link", { name: "Protocol", exact: true });
  await expect(protocol).toBeVisible();
  await expect(protocol).toHaveAttribute("href", "/protocol-status");
  await expect(landing.locator("main")).not.toContainText("HIP-4 SDK");
  await protocol.click();
  await expect(landing).toHaveURL(base + "/protocol-status");
  await expect(
    landing.getByRole("heading", { name: "Protocol status." }),
  ).toBeVisible();
  await expect(landing.locator("main")).toContainText(
    "Separate, explicit maintainer authorization",
  );
  await expect(landing.locator("tbody tr")).toHaveCount(19);
  const multiple = await browser.newPage();
  await multiple.addInitScript(
    ({ owner, other }) => {
      window.__selected = [];
      const first = {
        request: async ({ method }) => {
          window.__selected.push(["first", method]);
          return [owner];
        },
      };
      const second = {
        request: async ({ method }) => {
          window.__selected.push(["second", method]);
          return [other];
        },
      };
      window.ethereum = first;
      window.addEventListener("eip6963:requestProvider", () => {
        for (const [name, provider] of [
          ["First wallet", first],
          ["Second wallet", second],
        ])
          window.dispatchEvent(
            new CustomEvent("eip6963:announceProvider", {
              detail: { info: { name }, provider },
            }),
          );
      });
    },
    { owner, other },
  );
  await multiple.goto(base);
  await expect(multiple.getByLabel("Wallet provider")).toBeVisible();
  expect(await multiple.evaluate(() => window.__selected)).toEqual([]);
  await multiple.getByLabel("Wallet provider").selectOption("1");
  await multiple
    .getByRole("button", { name: "Connect wallet", exact: true })
    .click();
  await expect(
    multiple.getByRole("button", { name: `Disconnect wallet ${other}` }),
  ).toBeVisible();
  expect(await multiple.evaluate(() => window.__selected)).toEqual([
    ["second", "eth_requestAccounts"],
  ]);
  await multiple
    .getByRole("button", { name: `Disconnect wallet ${other}` })
    .click();
  await expect(
    multiple.getByRole("button", { name: "Connect wallet", exact: true }),
  ).toBeVisible();
  console.log(
    "Wallet consent, cancellation, rejection, invalid accounts, stale responses, account/chain invalidation, native draft export and protocol status passed; zero signatures/transactions/API writes.",
  );
} finally {
  await browser.close();
}
