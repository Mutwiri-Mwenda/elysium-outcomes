const stable = (value: unknown): string =>
  JSON.stringify(value, (_key, item) =>
    item && typeof item === "object" && !Array.isArray(item)
      ? Object.fromEntries(
          Object.entries(item).sort(([a], [b]) => a.localeCompare(b)),
        )
      : item,
  );
export type TestnetPlan = {
  id: string;
  approved: boolean;
  owner: string;
  network: string;
  outcome: string;
  side: number;
  price: string;
  quantity: string;
  maxNotional: string;
  startsAt: string;
  endsAt: string;
};
export type NativeSignature = { r: string; s: string; v: number };
export type NativeCommitment = {
  nonce: string;
  expiresAfter: string;
  actionHash: string;
  digest: string;
};
export type TestnetRecord = {
  preparedCancellation?: NativeCommitment;
  cancellationAuthorization?: NativeCommitment;
  mode: string;
  state: string;
  filled: string;
  orderId?: string;
  intent: {
    nativeAuthorization: NativeCommitment;
    approvalId: string;
    binding: {
      provider: string;
      network: string;
      owner: string;
      signer: string;
      outcomeId: string;
      side: number;
      assetId: string;
      clientOrderId: string;
    };
    direction: string;
    timeInForce: string;
    price: string;
    quantity: string;
    expiresAt: string;
  };
};
export type TestnetReview = {
  approvalId: string;
  record: TestnetRecord;
  preview: {
    provider: string;
    network: string;
    owner: string;
    signer: string;
    purpose: string;
    action: Record<string, unknown>;
    actionHash: string;
    digest: string;
    nonce: string;
    expiresAfter: string;
    liveEnabled: boolean;
    typedData: {
      domain: Record<string, unknown>;
      types: Record<string, unknown>;
      primaryType: string;
      message: { source: string; connectionId: string };
    };
  };
};
export function validateTestnetSigning(
  plan: TestnetPlan,
  review: TestnetReview,
  owner: string | null,
  network: string,
  now = Date.now(),
) {
  const p = review.preview,
    b = review.record.intent.binding;
  if (
    !plan.approved ||
    network !== "testnet" ||
    plan.network !== "testnet" ||
    !owner ||
    owner !== plan.owner ||
    plan.id !== review.approvalId ||
    !Number.isFinite(Date.parse(plan.startsAt)) ||
    !Number.isFinite(Date.parse(plan.endsAt)) ||
    now < Date.parse(plan.startsAt) ||
    now >= Date.parse(plan.endsAt) ||
    Date.parse(plan.endsAt) - Date.parse(plan.startsAt) > 900000
  )
    throw Error(
      "Explicit active testnet approval and the proposed account are required.",
    );
  if (
    !p.liveEnabled ||
    p.network !== "testnet" ||
    p.provider !== "hyperliquid" ||
    p.owner !== owner ||
    p.signer !== owner ||
    b.network !== "testnet" ||
    b.provider !== "hyperliquid" ||
    b.owner !== owner ||
    b.signer !== owner ||
    b.outcomeId !== "11074" ||
    b.side !== 1 ||
    b.assetId !== "100110741" ||
    plan.outcome !== b.outcomeId ||
    plan.side !== b.side ||
    plan.price !== "0.1" ||
    plan.quantity !== "100" ||
    plan.maxNotional !== "10" ||
    review.record.mode !== "testnet_native" ||
    review.record.intent.approvalId !== plan.id ||
    review.record.intent.price !== plan.price ||
    review.record.intent.quantity !== plan.quantity ||
    review.record.intent.direction !== "buy" ||
    review.record.intent.timeInForce !== "Alo"
  )
    throw Error("Immutable native order binding mismatch.");
  const commitment =
    p.purpose === "cancel"
      ? review.record.preparedCancellation
      : review.record.intent.nativeAuthorization;
  if (
    !commitment ||
    commitment.nonce !== p.nonce ||
    commitment.expiresAfter !== p.expiresAfter ||
    commitment.actionHash !== p.actionHash ||
    commitment.digest !== p.digest
  )
    throw Error("Durable native authorization commitment mismatch.");
  const expiry = Number(p.expiresAfter),
    nonce = Number(p.nonce);
  if (
    !Number.isSafeInteger(expiry) ||
    !Number.isSafeInteger(nonce) ||
    expiry <= now ||
    expiry > now + 300000 ||
    expiry - nonce > 120000 ||
    expiry > Date.parse(plan.endsAt) ||
    nonce < now - 172800000 ||
    nonce > now + 86400000
  )
    throw Error("Native authorization expired or invalid.");
  const typed = p.typedData;
  const domain = {
    name: "Exchange",
    version: "1",
    chainId: 1337,
    verifyingContract: "0x0000000000000000000000000000000000000000",
  };
  if (
    stable(typed.domain) !== stable(domain) ||
    typed.primaryType !== "Agent" ||
    typed.message.source !== "b" ||
    typed.message.connectionId !== p.actionHash ||
    !/^0x[0-9a-f]{64}$/.test(p.actionHash) ||
    !/^0x[0-9a-f]{64}$/.test(p.digest) ||
    !/^0x[0-9a-f]{32}$/.test(b.clientOrderId)
  )
    throw Error("Canonical Hyperliquid testnet signing domain required.");
  const types = {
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
  };
  if (stable(typed.types) !== stable(types))
    throw Error("Unexpected native signing schema.");
  if (p.purpose === "order") {
    const expected = {
      type: "order",
      orders: [
        {
          a: 100110741,
          b: true,
          p: "0.1",
          s: "100",
          r: false,
          t: { limit: { tif: "Alo" } },
          c: b.clientOrderId,
        },
      ],
      grouping: "na",
    };
    if (
      JSON.stringify(p.action) !== JSON.stringify(expected) ||
      !["awaiting_authorization", "authorized"].includes(review.record.state)
    )
      throw Error("Reviewed native order changed.");
  } else if (p.purpose === "cancel") {
    const expected = {
      type: "cancelByCloid",
      cancels: [{ asset: 100110741, cloid: b.clientOrderId }],
    };
    if (
      JSON.stringify(p.action) !== JSON.stringify(expected) ||
      !["open", "partially_filled"].includes(review.record.state)
    )
      throw Error("Reviewed cancellation changed.");
  } else throw Error("Unsupported native authorization purpose.");
}
