const baseURL = process.env.BASE_URL || "http://127.0.0.1:3000";
import { chromium, expect } from "@playwright/test";
const b = await chromium.launch({ channel: "chrome" });
const p = await b.newPage();
await p.goto(baseURL + "/markets");
await p.getByText("322 market definitions").waitFor();
const feature = p.getByRole("region", { name: "Featured market", exact: true });
await expect(feature.getByRole("link", { name: "Trade" })).toHaveAttribute(
  "href",
  /#trade-ticket$/,
);
await feature.getByRole("button", { name: /Market \(/ }).click();
await expect(feature.getByLabel("Historical probability chart")).toBeVisible();
await feature.getByRole("button", { name: "Recent trades" }).click();
await expect(feature.getByText("Recent executions unavailable.")).toBeVisible();
await p.keyboard.press("Control+k");
await expect(p.getByRole("textbox", { name: "Search markets" })).toBeFocused();
await p.getByLabel("Search markets").fill("62958");
const results = p.getByRole("table", {
  name: "Markets with indicative side prices",
});
await expect(results.getByRole("link", { name: /#62958$/ })).toBeVisible();
await expect(feature.getByRole("definition").first()).toHaveText("54.86%");
await expect(feature.getByRole("link", { name: "Trade" })).toHaveAttribute(
  "href",
  "/markets/62958?network=mainnet&side=0#trade-ticket",
);
await p.getByLabel("Card view").click();
await p
  .getByRole("article")
  .getByRole("link", { name: /#62958/ })
  .click();
await p.getByText("0.548685", { exact: true }).waitFor();
await p.getByRole("button", { name: "No Side 1" }).click();
await p.getByText("0.452995", { exact: true }).waitFor();
await p.getByText("Load historical example").click();
await p.getByText("Reported fraction 1.0").waitFor();
await p.getByLabel("Source network").selectOption("testnet");
await p.goto(baseURL + "/markets");
await p.getByText("723 market definitions").waitFor();
await p.getByRole("button", { name: "Sports", exact: true }).click();
await p.getByLabel("Grouped questions").check();
await results.getByRole("link", { name: /#\d+$/ }).first().click();
await p.getByText("Load historical example").click();
await p.getByText("Reported fraction 0.0").waitFor();
await p.getByLabel("Outcome ID").fill("17209");
await p.getByRole("button", { name: "Look up", exact: true }).click();
await p.getByText("No report returned. Lifecycle remains unknown.").waitFor();
await p.goto(baseURL + "/portfolio");
await p.getByLabel("Public account address").fill("bad");
await p.getByRole("button", { name: "View balances" }).click();
await p.getByText("Enter a 20-byte address starting with 0x.").waitFor();
console.log(
  "Search, card view, both sides, both networks, grouped question, present/absent settlement, invalid address passed.",
);
await b.close();
