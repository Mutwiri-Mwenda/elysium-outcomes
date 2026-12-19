"use client";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { assetSymbol } from "@/lib/api";
import type { Feed } from "@/lib/pulse";

export type Asset = z.infer<typeof assetSymbol>;
const price = z
  .string()
  .max(128)
  .regex(/^(0|[1-9]\d*)(\.\d+)?$/);
const bar = z.object({
  time: z.number().int().positive(),
  open: price,
  high: price,
  low: price,
  close: price,
});
const chart = z.object({
  symbol: assetSymbol,
  provider: z.enum(["coingecko", "hyperliquid-perp"]),
  state: z.enum(["fresh", "stale", "unavailable"]),
  observedAt: z.string().datetime().optional(),
  intervalMs: z.number().int().positive(),
  bars: z.array(bar).max(1000).optional(),
});
export async function readChart(
  symbol: Asset,
  feed: Feed,
  path: string,
  ms: number,
  signal: AbortSignal,
) {
  const response = await fetch("/api/underlyings/" + symbol + "/" + path, {
    signal,
  });
  if (!response.ok) throw Error("Price history unavailable");
  const data = chart.parse(await response.json());
  if (
    data.symbol !== symbol ||
    data.provider !== feed ||
    data.intervalMs !== ms ||
    data.bars?.some((v, i, a) => v.time % ms || (i && v.time <= a[i - 1].time))
  )
    throw Error("Unexpected series");
  return data;
}
export function useOHLC(symbol: Asset, days: number, enabled: boolean) {
  const ttl = days === 1 ? 900000 : 7200000;
  return useQuery<z.infer<typeof chart>>({
    queryKey: ["pulse", symbol, days],
    enabled,
    retry: false,
    staleTime: (q) => (q.state.data?.bars ? ttl : 60000),
    gcTime: ttl,
    refetchInterval: (q) => (q.state.data?.bars ? ttl : 300000),
    queryFn: ({ signal }) =>
      readChart(
        symbol,
        "coingecko",
        "ohlc/" + days,
        days === 1 ? 1800000 : 14400000,
        signal,
      ),
  });
}
