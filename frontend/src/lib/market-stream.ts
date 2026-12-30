import { z } from "zod";

const uint = z.string().regex(/^(0|[1-9][0-9]{0,19})$/);
const exact = z
  .string()
  .max(256)
  .regex(/^\d+(\.\d+)?$/);
const level = z.object({ price: exact, quantity: exact, orders: uint });
export const marketEventSchema = z.object({
  network: z.enum(["mainnet", "testnet"]),
  outcome: uint,
  side: z.enum(["0", "1"]),
  encoding: uint,
  coin: z.string(),
  state: z.enum([
    "connecting",
    "connected",
    "live",
    "reconnecting",
    "stale",
    "unavailable",
    "failed",
  ]),
  connected: z.boolean(),
  fresh: z.boolean(),
  connectionGeneration: z.string().regex(/^\d*$/),
  interestGeneration: z.string().regex(/^\d*$/),
  receivedAt: z.string().datetime({ offset: true }).nullable(),
  mode: z.enum(["upstream", "fixture"]),
  provenance: z.object({
    provider: z.literal("hyperliquid"),
    kind: z.enum(["websocket_observation", "historical_fixture"]),
    sourceTimestamp: uint.nullable(),
  }),
  data: z.unknown().pipe(
    z
      .object({
        coin: z.string(),
        time: uint,
        bids: z.array(level).max(200),
        asks: z.array(level).max(200),
        bestBid: exact.optional(),
        bestAsk: exact.optional(),
        midpoint: exact.optional(),
        spread: z
          .string()
          .max(256)
          .regex(/^-?\d+(\.\d+)?$/)
          .optional(),
        relativeSpread: z
          .string()
          .max(256)
          .regex(/^-?\d+(\.\d+)?$/)
          .optional(),
        bidDepth: exact.optional(),
        bidNotional: exact.optional(),
        askDepth: exact.optional(),
        askNotional: exact.optional(),
        bookState: z
          .enum(["empty", "one-sided", "two-sided", "crossed"])
          .optional(),
      })
      .nullable(),
  ),
});
export type MarketEvent = z.infer<typeof marketEventSchema>;
export function parseMarketEvent(
  raw: string,
  network: string,
  outcome: string,
  side: number,
): MarketEvent {
  if (raw.length > 2 * 1024 * 1024) throw new Error("Oversized market event");
  const e = marketEventSchema.parse(JSON.parse(raw));
  const encoding = (BigInt(outcome) * 10n + BigInt(side)).toString();
  if (
    e.network !== network ||
    e.outcome !== outcome ||
    e.side !== String(side) ||
    e.encoding !== encoding ||
    e.coin !== `#${encoding}` ||
    (e.data && e.data.coin !== e.coin)
  )
    throw new Error("Market event identity mismatch");
  if (
    (e.state === "live") !== e.fresh ||
    (e.mode === "upstream"
      ? e.provenance.kind !== "websocket_observation"
      : e.provenance.kind !== "historical_fixture") ||
    (e.data && e.provenance.sourceTimestamp !== e.data.time)
  )
    throw new Error("Inconsistent market event provenance or freshness");
  if (
    e.fresh &&
    (e.mode !== "upstream" ||
      e.state !== "live" ||
      !e.connected ||
      !e.data ||
      !e.receivedAt)
  )
    throw new Error("Invalid live state");
  return e;
}
// Move the decimal point exactly; prices never pass through binary floating point.
export function probability(price?: string): string | undefined {
  if (!price || !/^\d+(\.\d+)?$/.test(price)) return;
  const [whole, fraction = ""] = price.split(".");
  const value = BigInt(whole + fraction),
    scale = 10n ** BigInt(fraction.length);
  if (value > scale) return;
  const digits = (value * 100n).toString().padStart(fraction.length + 1, "0");
  const result = fraction.length
    ? `${digits.slice(0, -fraction.length)}.${digits.slice(-fraction.length)}`.replace(
        /\.?0+$/,
        "",
      )
    : digits;
  return `${result}%`;
}
