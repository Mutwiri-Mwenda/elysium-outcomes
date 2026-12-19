"use client";

import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { assetSymbol, type Market } from "@/lib/api";
import { thresholdMove } from "@/lib/terminal-math";
import { numberText } from "@/lib/intelligence";

type SymbolName = z.infer<typeof assetSymbol>;
const decimal = z
  .string()
  .max(128)
  .regex(/^-?\d+(\.\d+)?$/);
const price = z
  .string()
  .max(128)
  .regex(/^\d+(\.\d+)?$/);
const time = z.string().datetime();
const state = z.enum(["fresh", "stale", "unavailable"]);
const quote = z.object({
  price,
  marketCap: price.optional(),
  volume24h: price.optional(),
  change24h: decimal.optional(),
  sourceAt: time,
  freshUntil: time,
  state,
});
const schema = z.object({
  provider: z.literal("coingecko"),
  currency: z.literal("USD"),
  state,
  observedAt: time.optional(),
  symbol: assetSymbol.optional(),
  quotes: z.partialRecord(assetSymbol, quote).optional(),
  freshUntil: time.optional(),
  points: z
    .array(z.object({ at: time, price }))
    .min(2)
    .max(200)
    .optional(),
});
function useAssets(symbol?: SymbolName) {
  return useQuery({
    queryKey: ["coingecko", symbol ?? "quotes"],
    retry: false,
    staleTime: 60000,
    refetchInterval: symbol ? 3600000 : 600000,
    queryFn: async ({ signal }) => {
      const response = await fetch(
        "/api/underlyings" + (symbol ? "/" + symbol : ""),
        { signal },
      );
      if (!response.ok) throw Error("Asset data unavailable");
      const data = schema.parse(await response.json());
      if (data.symbol !== symbol) throw Error("Unexpected asset");
      return data;
    },
  });
}
function usd(value?: string, digits = 128) {
  if (!value) return "Unavailable";
  const [whole, frac] = numberText(value, digits).split(".");
  return (
    "$" + whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",") + (frac ? "." + frac : "")
  );
}
const utc = (date: string) => new Date(date).toUTCString();
function History({ symbol, now }: { symbol: SymbolName; now: number }) {
  const query = useAssets(symbol);
  const data = query.data;
  const points = data?.points;
  if (query.isLoading) return <p>Loading price history…</p>;
  if (
    query.isError ||
    !points ||
    !data?.freshUntil ||
    data.state === "unavailable"
  )
    return <p>Price history unavailable.</p>;
  const start = Date.parse(points[0].at),
    end = Date.parse(points.at(-1)!.at);
  const prices = points.map((p) => Number(p.price));
  const lo = Math.min(...prices),
    hi = Math.max(...prices);
  const line = points
    .map((p, i) =>
      [
        (600 * (Date.parse(p.at) - start)) / (end - start),
        hi === lo ? 60 : 112 - (104 * (prices[i] - lo)) / (hi - lo),
      ].join(","),
    )
    .join(" ");
  return (
    <figure className="asset-chart">
      <figcaption>
        {symbol} · 7-day USD price ·{" "}
        {data.state === "fresh" && now < Date.parse(data.freshUntil)
          ? "Fresh"
          : "Stale"}
      </figcaption>
      <svg
        role="img"
        aria-label={symbol + " historical USD prices"}
        viewBox="0 0 600 120"
        preserveAspectRatio="none"
      >
        <polyline
          points={line}
          vectorEffect="non-scaling-stroke"
          strokeWidth="2"
          fill="none"
          stroke="currentColor"
        />
      </svg>
      <div>
        <span>
          {usd(points[0].price)} · {utc(points[0].at)}
        </span>
        <span>
          {usd(points.at(-1)!.price)} · {utc(points.at(-1)!.at)}
        </span>
      </div>
    </figure>
  );
}
export function Underlyings({ market }: { market?: Market }) {
  if (market && !market.underlying)
    return (
      <p className="small-note">
        Underlying asset data unavailable · no verified mapping.
      </p>
    );
  return <AssetPanel key={market?.id ?? "all"} asset={market?.underlying} />;
}
function AssetPanel({ asset }: { asset?: Market["underlying"] }) {
  const query = useAssets();
  const [selected, setSelected] = useState<SymbolName>();
  const [now, setNow] = useState(0);
  useEffect(() => {
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 15000);
    return () => clearInterval(timer);
  }, []);
  const quotes = query.isError ? undefined : query.data?.quotes;
  if (!quotes)
    return (
      <p className="small-note">
        {query.isLoading
          ? "Loading underlying asset prices…"
          : "CoinGecko underlying asset data unavailable."}
      </p>
    );
  return (
    <section
      className="panel asset-panel"
      aria-label="Underlying asset metrics"
    >
      <div className="asset-heading">
        <h2>Underlying assets · USD</h2>
        <a className="text-link" href="https://www.coingecko.com/en/api">
          Data provided by CoinGecko
        </a>
      </div>
      <p className="small-note">
        Global asset prices and volume. HIP-4 trading, settlement references and
        outcome probabilities are independent.
      </p>
      <div className="asset-grid">
        {(asset ? [asset.symbol] : assetSymbol.options).map((symbol) => {
          const q = quotes[symbol];
          if (!q) return <div key={symbol}>{symbol} · Unavailable</div>;
          const fresh =
            q.state === "fresh" && now > 0 && now < Date.parse(q.freshUntil);
          const move =
            fresh && asset?.threshold
              ? thresholdMove(q.price, asset.threshold)
              : undefined;
          return (
            <div key={symbol}>
              <strong>
                {symbol} · {usd(q.price)}
              </strong>
              <dl>
                <div>
                  <dt>24h change</dt>
                  <dd>
                    {q.change24h
                      ? numberText(q.change24h, 4) + "%"
                      : "Unavailable"}
                  </dd>
                </div>
                <div>
                  <dt>Market cap</dt>
                  <dd>{usd(q.marketCap, 2)}</dd>
                </div>
                <div>
                  <dt>Asset volume · 24h</dt>
                  <dd>{usd(q.volume24h, 2)}</dd>
                </div>
                {asset?.threshold && (
                  <>
                    <div>
                      <dt>HIP-4 threshold</dt>
                      <dd>{usd(asset.threshold)}</dd>
                    </div>
                    <div>
                      <dt>USD distance</dt>
                      <dd>{move ? usd(move.distance) : "Unavailable"}</dd>
                    </div>
                    <div>
                      <dt>Move to threshold</dt>
                      <dd>
                        {move
                          ? move.delta === "0"
                            ? "At threshold"
                            : (move.delta.startsWith("-") ? "Down " : "Up ") +
                              usd(move.distance) +
                              " (≈ " +
                              move.percent +
                              "%)"
                          : "Unavailable"}
                      </dd>
                    </div>
                  </>
                )}
              </dl>
              <p className="small-note">
                {fresh ? "Fresh" : "Stale"} · {utc(q.sourceAt)}
              </p>
              <button
                className="text-link"
                aria-expanded={selected === symbol}
                onClick={() =>
                  setSelected(selected === symbol ? undefined : symbol)
                }
              >
                {selected === symbol ? "Hide" : "View"} {symbol} 7-day chart
              </button>
            </div>
          );
        })}
      </div>
      {selected && <History symbol={selected} now={now} />}
    </section>
  );
}
