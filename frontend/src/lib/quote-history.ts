import { z } from "zod";
const decimal = z
  .string()
  .max(256)
  .regex(/^-?\d+(\.\d+)?$/);
export const pointSchema = z.object({
  network: z.enum(["mainnet", "testnet"]),
  encoding: z.string().regex(/^\d{1,20}$/),
  coin: z.string(),
  time: z.string().regex(/^\d{1,16}$/),
  receivedAt: z.string().datetime({ offset: true }),
  bestBid: decimal.optional(),
  bestAsk: decimal.optional(),
  midpoint: decimal.optional(),
  spread: decimal.optional(),
  bidDepth: decimal,
  askDepth: decimal,
  bookState: z.enum(["empty", "one-sided", "two-sided", "crossed"]),
});
export type QuotePoint = z.infer<typeof pointSchema>;
export const candleSchema = z.object({
  time: z.string().regex(/^\d{1,16}$/),
  endTime: z.string().regex(/^\d{1,16}$/),
  coin: z.string(),
  interval: z.string(),
  open: decimal,
  close: decimal,
  high: decimal,
  low: decimal,
  volume: decimal,
  trades: z.string().regex(/^\d{1,20}$/),
});
export const historySchema = z.object({
  network: z.enum(["mainnet", "testnet"]),
  outcome: z.string(),
  side: z.string(),
  encoding: z.string(),
  coin: z.string(),
  kind: z.enum(["kataret_recorded", "historical_fixture", "controlled_test"]),
  status: z.enum(["empty", "partial"]),
  partial: z.boolean(),
  range: z.string(),
  interval: z.enum(["5000", "60000", "300000", "3600000", "86400000"]),
  points: z.array(pointSchema).max(2048),
  coverageStart: z.string().nullable(),
  coverageEnd: z.string().nullable(),
  recordingError: z.string().nullable(),
  preferredSource: z
    .enum([
      "kataret_recorded",
      "historical_fixture",
      "controlled_test",
      "hyperliquid_native",
    ])
    .optional(),
  native: z
    .object({
      status: z.enum(["available", "empty", "unavailable"]),
      observedAt: z.string().datetime({ offset: true }).nullable().optional(),
      candles: z.array(candleSchema).max(2048),
    })
    .optional(),
});
export type History = z.infer<typeof historySchema>;
export function parseHistory(
  raw: unknown,
  network: string,
  outcome: string,
  side: number,
): History {
  const h = historySchema.parse(raw);
  const enc = (BigInt(outcome) * 10n + BigInt(side)).toString();
  if (
    h.network !== network ||
    h.outcome !== outcome ||
    h.side !== String(side) ||
    h.encoding !== enc ||
    h.coin !== `#${enc}`
  )
    throw Error("History identity mismatch");
  let previous = 0n;
  for (const p of h.points) {
    const time = BigInt(p.time);
    if (
      p.network !== network ||
      p.encoding !== enc ||
      p.coin !== h.coin ||
      time <= previous ||
      (p.bookState !== "two-sided" && p.midpoint !== undefined)
    )
      throw Error("Invalid historical observation");
    previous = time;
  }
  let previousCandle = 0n;
  for (const c of h.native?.candles || []) {
    if (
      c.coin !== h.coin ||
      BigInt(c.time) <= previousCandle ||
      BigInt(c.endTime) < BigInt(c.time)
    )
      throw Error("Native candle identity or chronology mismatch");
    previousCandle = BigInt(c.time);
  }
  return h;
}
export function mergeQuotes(
  history: QuotePoint[],
  live: QuotePoint[],
  start: number,
  end: number,
  interval?: number,
) {
  const points = new Map<string, QuotePoint>();
  for (const p of [...history, ...live])
    if (BigInt(p.time) >= BigInt(start) && BigInt(p.time) <= BigInt(end))
      points.set(p.time, p);
  const sorted = [...points.values()].sort((a, b) =>
    BigInt(a.time) < BigInt(b.time) ? -1 : 1,
  );
  if (interval) {
    const buckets = new Map<bigint, QuotePoint>();
    for (const p of sorted) buckets.set(BigInt(p.time) / BigInt(interval), p);
    return [...buckets.values()].slice(-2048);
  }
  return [...points.values()]
    .sort((a, b) => (BigInt(a.time) < BigInt(b.time) ? -1 : 1))
    .slice(-2048);
}
