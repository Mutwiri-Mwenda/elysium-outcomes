"use client";

import { useEffect, useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { assetSymbol, type Market } from "@/lib/api";
import { thresholdMove } from "@/lib/terminal-math";
import { compact, money, type Bar } from "@/lib/pulse";
import { useOHLC } from "./pulse-data";
import dynamic from "next/dynamic";
import { ChevronDown } from "lucide-react";
const AssetChart = dynamic(() => import("./asset-chart"), {
  ssr: false,
  loading: () => <div className="pulse-loading" aria-label="Loading chart" />,
});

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
  quotes: z.partialRecord(assetSymbol, quote).optional(),
});
function useAssets() {
  return useQuery({
    queryKey: ["coingecko", "quotes"],
    retry: false,
    staleTime: 60000,
    refetchInterval: 600000,
    queryFn: async ({ signal }) => {
      const response = await fetch("/api/underlyings", { signal });
      if (!response.ok) throw Error("Asset data unavailable");
      return schema.parse(await response.json());
    },
  });
}
const assets = {
  BTC: ["Bitcoin", "bitcoin.png"],
  ETH: ["Ethereum", "ethereum.png"],
  HYPE: ["Hyperliquid", "hyperliquid.jpg"],
  SOL: ["Solana", "solana.png"],
};
function Spark({ bars }: { bars: Bar[] }) {
  const id = useId();
  const values = bars.map((b) => Number(b.close)),
    min = Math.min(...values),
    max = Math.max(...values);
  const span = bars.at(-1)!.time - bars[0].time;
  const paths: string[][] = [];
  bars.forEach((b, i) => {
    if (!i || b.time - bars[i - 1].time !== 14400000) paths.push([]);
    paths
      .at(-1)!
      .push(
        ((b.time - bars[0].time) * 260) / span +
          "," +
          (max === min ? 24 : 44 - (40 * (values[i] - min)) / (max - min)),
      );
  });
  return (
    <svg
      className="pulse-spark"
      viewBox="0 0 260 54"
      preserveAspectRatio="none"
      aria-label="Seven-day close prices"
      role="img"
      data-direction={
        values.at(-1)! > values[0]
          ? "up"
          : values.at(-1)! < values[0]
            ? "down"
            : "flat"
      }
    >
      <defs>
        <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="currentColor" stopOpacity=".27" />
          <stop offset="100%" stopColor="currentColor" stopOpacity="0" />
        </linearGradient>
      </defs>
      {paths.map((p, i) => (
        <g key={i}>
          <polygon
            points={
              p.join(" ") +
              " " +
              p.at(-1)!.split(",")[0] +
              ",54 " +
              p[0].split(",")[0] +
              ",54"
            }
            fill={"url(#" + id + ")"}
          />
          <polyline
            points={p.join(" ")}
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
            fill="none"
          />
        </g>
      ))}
    </svg>
  );
}
function AssetCard({
  symbol,
  q,
  now,
  active,
  toggle,
}: {
  symbol: SymbolName;
  q?: z.infer<typeof quote>;
  now: number;
  active: boolean;
  toggle: () => void;
}) {
  const history = useOHLC(symbol, 7, !!q);
  const [name, icon] = assets[symbol];
  const change = q?.change24h;
  const stale = q && (q.state !== "fresh" || now >= Date.parse(q.freshUntil));
  const bars = history.data?.bars;
  return (
    <button
      type="button"
      className="pulse-card"
      onClick={toggle}
      aria-expanded={active}
    >
      <span className="sr-only">
        {(active ? "Hide " : "View ") + symbol + " 7-day chart"}
      </span>
      <span className="pulse-row">
        <span className="pulse-brand">
          <img src={"/assets/" + icon} alt="" width="26" height="26" />
          {name}
          <small>{symbol}</small>
        </span>
        <ChevronDown size={17} aria-hidden />
      </span>
      <span
        className="pulse-row pulse-price"
        title={q ? new Date(q.sourceAt).toUTCString() : undefined}
      >
        <strong title={q?.price}>
          <span className="sr-only">{symbol} · </span>
          {q ? money(q.price) : "Unavailable"}
        </strong>
        {change && (
          <span
            data-direction={
              change.startsWith("-")
                ? "down"
                : /^0(\.0+)?$/.test(change)
                  ? "flat"
                  : "up"
            }
          >
            {!change.startsWith("-") && !/^0(\.0+)?$/.test(change) ? "+" : ""}
            {compact(change, false)}%
          </span>
        )}
      </span>
      {history.isLoading ? (
        <span className="pulse-loading" />
      ) : bars && bars.length > 1 ? (
        <Spark bars={bars} />
      ) : (
        <span className="pulse-empty">7D history unavailable</span>
      )}
      <span className="pulse-row pulse-stats">
        <span>
          Cap <b>{q?.marketCap ? "$" + compact(q.marketCap) : "—"}</b>
        </span>
        <span>
          24h vol <b>{q?.volume24h ? "$" + compact(q.volume24h) : "—"}</b>
        </span>
      </span>
      {(stale ||
        history.data?.state === "stale" ||
        (bars && now - bars.at(-1)!.time > 28860000) ||
        history.isError) && (
        <span className="pulse-warning">
          {stale ? "Stale price" : "Stale history"}
        </span>
      )}
    </button>
  );
}
export function Underlyings({
  market,
  compact: compactLayout,
  featured,
}: {
  market?: Market;
  compact?: boolean;
  featured?: boolean;
}) {
  if (market && !market.underlying)
    return <p className="small-note">No verified underlying asset mapping.</p>;
  return (
    <AssetPanel
      key={market?.id ?? "all"}
      asset={market?.underlying}
      compactLayout={compactLayout}
      featured={featured}
    />
  );
}
function AssetPanel({
  asset,
  compactLayout,
  featured,
}: {
  asset?: Market["underlying"];
  compactLayout?: boolean;
  featured?: boolean;
}) {
  const query = useAssets();
  const [selected, setSelected] = useState<SymbolName | undefined>(
    featured ? asset?.symbol : undefined,
  );
  const [now, setNow] = useState(0);
  useEffect(() => {
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 15000);
    return () => clearInterval(timer);
  }, []);
  const quotes = query.isError ? undefined : query.data?.quotes;
  const q = asset && quotes?.[asset.symbol];
  const move =
    q &&
    asset.threshold &&
    q.state === "fresh" &&
    now &&
    now < Date.parse(q.freshUntil)
      ? thresholdMove(q.price, asset.threshold)
      : undefined;
  const observed = query.data?.observedAt;
  if (!quotes && !query.isLoading && !selected)
    return (
      <details className="pulse-off">
        <summary>Market Pulse · CoinGecko unavailable</summary>
        <button
          className="text-link"
          onClick={() => setSelected(asset?.symbol ?? "BTC")}
        >
          Explore Hyperliquid perpetual charts
        </button>
      </details>
    );
  return (
    <section
      className={
        featured
          ? "pulse pulse-featured"
          : compactLayout
            ? "pulse pulse-compact"
            : "pulse"
      }
      aria-label="Underlying asset metrics"
    >
      {!featured && (
        <>
          <div className="pulse-row pulse-head">
            <h2>Market Pulse</h2>
            <span>USD · 24h change · 7D trend</span>
          </div>
          <div className={asset ? "pulse-cards pulse-single" : "pulse-cards"}>
            {(asset ? [asset.symbol] : assetSymbol.options).map((s) =>
              query.isLoading ? (
                <div key={s} className="pulse-loading" />
              ) : (
                <AssetCard
                  key={s}
                  symbol={s}
                  q={quotes?.[s]}
                  now={now}
                  active={selected === s}
                  toggle={() => setSelected(selected === s ? undefined : s)}
                />
              ),
            )}
            {asset?.threshold && (
              <div className="pulse-target">
                <div>
                  <span>HIP-4 threshold</span>
                  <b title={asset.threshold}>{money(asset.threshold)}</b>
                </div>
                <div>
                  <span>USD distance</span>
                  <b title={move?.distance}>
                    {move ? money(move.distance) : "—"}
                  </b>
                </div>
                <div>
                  <span>Move to threshold</span>
                  <b title={move?.percent}>
                    {move
                      ? move.delta === "0"
                        ? "At threshold"
                        : (move.delta.startsWith("-") ? "Down " : "Up ") +
                          money(move.distance) +
                          " (≈ " +
                          compact(move.percent, false, 4) +
                          "%)"
                      : "Unavailable"}
                  </b>
                </div>
              </div>
            )}
          </div>
        </>
      )}
      <div className="pulse-row pulse-foot">
        <span>
          {asset
            ? "Asset data · venue rules govern settlement"
            : "Global asset cap and volume"}
          {observed && (
            <time dateTime={observed} title={new Date(observed).toUTCString()}>
              {" "}
              · {observed.slice(11, 16)} UTC
            </time>
          )}
        </span>
        <a href="https://www.coingecko.com/en/api">
          Data provided by CoinGecko
        </a>
      </div>
      {selected && !query.isLoading && (
        <AssetChart
          key={selected}
          symbol={selected}
          target={asset?.threshold}
          now={now}
          hasSpot={!!quotes?.[selected]}
          spot={
            quotes?.[selected]?.state === "fresh" &&
            now < Date.parse(quotes[selected]!.freshUntil)
              ? quotes[selected]!.price
              : undefined
          }
        />
      )}
    </section>
  );
}
