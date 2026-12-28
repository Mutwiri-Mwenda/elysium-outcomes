import { test } from "node:test";
import assert from "node:assert/strict";
import { validateTestnetSigning } from "./src/lib/testnet.ts";
const owner = "0x688cba22ff1d23caf9d885f1b14ac19adef2af52";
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
const binding = {
  provider: "hyperliquid",
  network: "testnet",
  owner,
  signer: owner,
  outcomeId: "11074",
  side: 1,
  assetId: "100110741",
  clientOrderId: "0x1234567890abcdef1234567890abcdef",
};
const typedData = {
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
};
const review = {
  approvalId: plan.id,
  record: {
    mode: "testnet_native",
    state: "awaiting_authorization",
    filled: "0",
    intent: {
      nativeAuthorization: {
        nonce: String(now),
        expiresAfter: String(now + 120000),
        actionHash: "0x" + "1".repeat(64),
        digest: "0x" + "2".repeat(64),
      },
      approvalId: plan.id,
      binding,
      direction: "buy",
      timeInForce: "Alo",
      price: "0.1",
      quantity: "100",
      expiresAt: new Date(now + 120000).toISOString(),
    },
  },
  preview: {
    provider: "hyperliquid",
    network: "testnet",
    owner,
    signer: owner,
    purpose: "order",
    action: {
      type: "order",
      orders: [
        {
          a: 100110741,
          b: true,
          p: "0.1",
          s: "100",
          r: false,
          t: { limit: { tif: "Alo" } },
          c: binding.clientOrderId,
        },
      ],
      grouping: "na",
    },
    actionHash: typedData.message.connectionId,
    digest: "0x" + "2".repeat(64),
    nonce: String(now),
    expiresAfter: String(now + 120000),
    liveEnabled: true,
    typedData,
  },
};
test("canonical native testnet signing and cancellation retain exact client identity", () => {
  assert.doesNotThrow(() =>
    validateTestnetSigning(plan, review, owner, "testnet", now),
  );
  const c = structuredClone(review);
  c.record.state = "open";
  c.record.orderId = "9007199254740993";
  c.preview.purpose = "cancel";
  c.record.preparedCancellation = c.record.intent.nativeAuthorization;
  c.preview.action = {
    type: "cancelByCloid",
    cancels: [{ asset: 100110741, cloid: binding.clientOrderId }],
  };
  assert.doesNotThrow(() =>
    validateTestnetSigning(plan, c, owner, "testnet", now),
  );
});
test("approval, network, owner, domain, expiry, action and schema cannot be altered", () => {
  for (const change of [
    (r) => (r.preview.network = "mainnet"),
    (r) => (r.preview.typedData.message.source = "a"),
    (r) => (r.preview.typedData.domain.chainId = 1),
    (r) => (r.preview.typedData.message.connectionId = "0x" + "3".repeat(64)),
    (r) => (r.preview.action.orders[0].s = "101"),
    (r) => (r.preview.action.orders[0].c = "0x" + "0".repeat(32)),
    (r) => (r.record.intent.binding.owner = "0x" + "0".repeat(40)),
    (r) => (r.record.intent.binding.assetId = "100110740"),
    (r) => (r.preview.expiresAfter = String(now - 1)),
    (r) => r.preview.typedData.types.Agent.reverse(),
  ]) {
    const r = structuredClone(review);
    change(r);
    assert.throws(() => validateTestnetSigning(plan, r, owner, "testnet", now));
  }
  assert.throws(() =>
    validateTestnetSigning(
      { ...plan, approved: false },
      review,
      owner,
      "testnet",
      now,
    ),
  );
  assert.throws(() =>
    validateTestnetSigning(plan, review, owner, "mainnet", now),
  );
  assert.throws(() =>
    validateTestnetSigning(plan, review, null, "testnet", now),
  );
});
