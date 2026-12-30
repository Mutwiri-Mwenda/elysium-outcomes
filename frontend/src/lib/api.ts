import { z } from "zod";
const decimal = z.string().regex(/^-?\d+(\.\d+)?$/);
export const assetSymbol = z.enum(["BTC", "ETH", "HYPE", "SOL"]);
export const marketSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  sides: z.array(z.string()).length(2),
  quote: z.string().nullable().optional(),
  underlying: z
    .object({
      symbol: assetSymbol,
      threshold: z
        .string()
        .regex(/^(0|[1-9]\d*)(\.\d+)?$/)
        .max(128)
        .optional(),
    })
    .optional(),
  resolutionDeadline: z
    .string()
    .regex(/^\d{8}-\d{4}$/)
    .optional(),
  feeScale: decimal.nullish(),
  deployerFeeScale: decimal.nullish(),
  groups: z.array(z.string()),
  category: z.string(),
  status: z
    .enum(["unknown", "reported-settled", "observed-active"])
    .default("unknown"),
  questions: z
    .array(
      z.object({ id: z.string(), name: z.string(), description: z.string() }),
    )
    .default([]),
  catalyst: z
    .object({
      time: z.string().datetime(),
      kind: z.string(),
      evidence: z.string(),
    })
    .optional(),
});
export type Market = z.infer<typeof marketSchema>;
export const bookSchema = z
  .object({
    coin: z.string(),
    time: z.string(),
    bids: z.array(
      z.object({ price: decimal, quantity: decimal, orders: z.string() }),
    ),
    asks: z.array(
      z.object({ price: decimal, quantity: decimal, orders: z.string() }),
    ),
    spotPx: decimal.optional(),
    bestBid: decimal.optional(),
    bestAsk: decimal.optional(),
    midpoint: decimal.optional(),
    spread: decimal.optional(),
    relativeSpread: decimal.optional(),
    bidDepth: decimal.optional(),
    bidNotional: decimal.optional(),
    askDepth: decimal.optional(),
    askNotional: decimal.optional(),
    bookState: z
      .enum(["empty", "one-sided", "two-sided", "crossed"])
      .optional(),
  })
  .nullable();
export const balanceSchema = z.object({
  coin: z.string(),
  total: decimal,
  hold: decimal,
  entryNotional: decimal,
  token: z.string().nullable().optional(),
  outcome: z.string().optional(),
  side: z.string().optional(),
});
export const settlementSchema = z
  .union([
    z.object({
      id: z.string(),
      name: z.string(),
      description: z.string(),
      fraction: decimal,
      complement: decimal,
      details: z.string(),
      authentication: z.string(),
      status: z.undefined().optional(),
    }),
    z.object({
      id: z.string(),
      status: z.literal(2),
      fraction: decimal,
      complement: decimal,
      details: z.string(),
      authentication: z.literal("Sequencer-attested"),
    }),
    z.object({
      id: z.string(),
      status: z.literal(3),
      fraction: z.undefined().optional(),
      complement: z.undefined().optional(),
      details: z.string(),
      authentication: z.literal("Sequencer-attested"),
    }),
  ])
  .nullable();
export const capabilitySchema = z.object({
  native: z
    .object({
      status: z.string(),
      observedAt: z.string(),
      chainId: z.number(),
      blockNumber: z.string(),
      blockHash: z.string(),
      preferredReads: z.array(z.string()).optional(),
      readStatus: z.string(),
      writeStatus: z.string(),
      fallbackReason: z.string(),
    })
    .optional(),
  version: z.string(),
  network: z.enum(["mainnet", "testnet"]),
  evidenceDate: z.string(),
  evidence: z.string(),
  execution: z.literal("disabled"),
  operations: z.array(
    z.object({
      operation: z.string(),
      enabled: z.boolean(),
      provider: z.enum(["hyperliquid", "elysium"]).nullable(),
      elysiumStatus: z.string(),
      hyperliquidStatus: z.string(),
      blocker: z.string().optional(),
    }),
  ),
});
export const provenanceSchema = z.object({
  fallbackReason: z.string().optional(),
  provider: z.enum(["hyperliquid", "application", "elysium"]),
  outcomeStatus: z.number().optional(),
  snapshot: z
    .object({
      coreHeight: z.string(),
      coreTimeMs: z.string(),
      epoch: z.string(),
      ageMs: z.string(),
    })
    .optional(),
  kind: z.enum([
    "websocket_observation",
    "http_observation",
    "historical_fixture",
    "application_policy",
    "sequencer_attested",
  ]),
  sourceTimestamp: z.string().nullable(),
});
export async function read<T>(
  path: string,
  schema: z.ZodType<T>,
  signal?: AbortSignal,
) {
  if (!path.startsWith("/api/"))
    throw new Error("Application API path required");
  const response = await fetch(path, { signal });
  if (!response.ok)
    throw new Error(
      response.status === 502
        ? "This observation is unavailable in the selected source."
        : "The request could not be completed.",
    );
  const result = z
    .object({
      network: z.enum(["mainnet", "testnet"]),
      mode: z.enum(["fixture", "upstream"]),
      observedAt: z.string().nullable(),
      provenance: provenanceSchema.optional(),
      owner: z.string().optional(),
      data: schema,
    })
    .parse(await response.json());
  const requested =
    new URL(path, "http://application.local").searchParams.get("network") ||
    "mainnet";
  const account = path.match(/^\/api\/balances\/([^/?]+)/);
  if (account && result.owner !== account[1])
    throw new Error("Observation owner mismatch");
  if (result.network !== requested)
    throw new Error("Observation network mismatch");
  if (
    result.provenance?.provider === "elysium" &&
    (result.network !== "testnet" ||
      result.mode !== "upstream" ||
      result.provenance.kind !== "sequencer_attested" ||
      !result.provenance.snapshot ||
      result.provenance.sourceTimestamp !==
        result.provenance.snapshot.coreTimeMs)
  )
    throw new Error("Invalid EL1Read provenance");
  return result;
}
export function title(m: Market) {
  const fields = Object.fromEntries(
    m.description.split("|").map((v) => {
      const i = v.indexOf(":");
      return [v.slice(0, i), v.slice(i + 1)];
    }),
  );
  if (m.name === "template:binaryPrice")
    return `${fields.perp || "Asset"} · ${fields.threshold || "price"} threshold`;
  if (fields.participant) return fields.participant;
  return m.name;
}
export const sampleAddress = "0x0334d8effe13d4a3e3b2e0b15b0c458fa69e428a";

// Documented template side prefixes have exact Yes/No display aliases here.
// The Market object and every protocol side string remain unchanged.
export function displaySide(market: Market, side: string) {
  if (market.name.startsWith("template:") && side === "template:Yes")
    return "Yes";
  if (market.name.startsWith("template:") && side === "template:No")
    return "No";
  return side;
}

// Format an identifier for display while retaining its original value on Market.
export function displayMarketTitle(market: Market) {
  const original = title(market);
  if (
    original !== market.name ||
    !/^template:[A-Za-z][A-Za-z0-9]*$/.test(original)
  )
    return original;
  const words = original
    .slice("template:".length)
    .replace(/([a-z])([A-Z0-9])/g, "$1 $2");
  return words.charAt(0).toUpperCase() + words.slice(1).toLowerCase();
}
