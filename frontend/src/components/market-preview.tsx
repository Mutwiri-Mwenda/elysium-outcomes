"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowUpRight,
  Bitcoin,
  ChartNoAxesColumnIncreasing,
  Cpu,
  Goal,
  Grid2X2,
  Landmark,
} from "lucide-react";
import { bookSchema, read, type Market } from "@/lib/api";
import {
  discoverySide,
  marketLink,
  marketName,
  probabilityText,
} from "@/lib/intelligence";
import { compact } from "@/lib/pulse";
import { midpointWarning } from "@/lib/terminal-math";
import { useMarketStream } from "@/lib/use-market-stream";
import { ProbabilityChart } from "./probability-chart";
import { Underlyings } from "./underlyings";
import { Executions, type useActivity } from "./executions";

const icons = {
  Crypto: Bitcoin,
  Sports: Goal,
  Macro: ChartNoAxesColumnIncreasing,
  Technology: Cpu,
  Politics: Landmark,
};
const logos = {
  BTC: "bitcoin.png",
  ETH: "ethereum.png",
  SOL: "solana.png",
  HYPE: "hyperliquid.jpg",
};

export function MarketIcon({
  category,
  symbol,
}: {
  category: string;
  symbol?: keyof typeof logos;
}) {
  const Icon = icons[category as keyof typeof icons] ?? Grid2X2;
  return (
    <span className="market-icon" aria-hidden="true">
      {symbol ? (
        <img src={"/assets/" + logos[symbol]} alt="" width="34" height="34" />
      ) : (
        <Icon size={22} />
      )}
    </span>
  );
}

export function marketQuestion(market: Market) {
  const asset = market.underlying;
  if (
    asset?.threshold &&
    ["Recurring", "template:binaryPrice"].includes(market.name)
  ) {
    const names = {
      BTC: "Bitcoin",
      ETH: "Ethereum",
      HYPE: "Hyperliquid",
      SOL: "Solana",
    };
    return `Will ${names[asset.symbol]} exceed $${asset.threshold}?`;
  }
  return marketName(market);
}

export function marketDeadline(market: Market) {
  const value = market.resolutionDeadline;
  if (value)
    return value.replace(
      /^(....)(..)(..)-(..)(..)$/,
      "$1-$2-$3 $4:$5 · zone unspecified",
    );
  if (market.catalyst?.kind === "Scheduled expiry")
    return (
      new Intl.DateTimeFormat("en-US", {
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
        timeZone: "UTC",
        hourCycle: "h23",
      }).format(new Date(market.catalyst.time)) + " UTC"
    );
  return "Unavailable";
}

export function MarketPreview({
  market,
  network,
  upstream,
  activity,
  volume,
}: {
  market: Market;
  network: string;
  upstream: boolean;
  activity?: ReturnType<typeof useActivity>["data"];
  volume?: string;
}) {
  const [chart, setChart] = useState<"asset" | "market">(
    market.underlying ? "asset" : "market",
  );
  const [depth, setDepth] = useState<"book" | "trades">("book");
  const live = useMarketStream(network, market.id, 0, upstream);
  const snapshot = useQuery({
    queryKey: ["book", network, market.id, 0],
    queryFn: ({ signal }) =>
      read(
        `/api/markets/${market.id}/book/0?network=${network}`,
        bookSchema,
        signal,
      ),
    retry: false,
  });
  const native =
    snapshot.data?.provenance?.provider === "elysium"
      ? snapshot.data
      : undefined;
  const book = live.event?.data ?? snapshot.data?.data;
  const fresh =
    live.state === "live" &&
    !!live.event?.fresh &&
    market.status !== "reported-settled";
  const warning = book && midpointWarning(book, fresh);
  const side = discoverySide(market, 0);
  return (
    <section className="market-preview" aria-label="Featured market">
      <div className="market-preview-title">
        <MarketIcon
          category={market.category}
          symbol={market.underlying?.symbol}
        />
        <div>
          <span className="micro">Markets / {market.category}</span>
          <h2>{marketQuestion(market)}</h2>
        </div>
        <Link
          className="market-trade"
          href={marketLink(market, network, 0, true)}
        >
          Trade <ArrowUpRight size={15} />
        </Link>
      </div>
      <dl className="market-preview-stats">
        <div>
          <dt>{warning ? "Unreliable midpoint" : "Indicative midpoint"}</dt>
          <dd>{probabilityText(book?.midpoint)}</dd>
        </div>
        <div>
          <dt>{side} volume · 24h</dt>
          <dd>{volume ?? "Unavailable"}</dd>
        </div>
        <div>
          <dt>Best bid · {side}</dt>
          <dd>{book?.bestBid ?? "Unavailable"}</dd>
        </div>
        <div>
          <dt>Best ask · {side}</dt>
          <dd>{book?.bestAsk ?? "Unavailable"}</dd>
        </div>
        <div>
          <dt>Resolution / expiry</dt>
          <dd>{marketDeadline(market)}</dd>
        </div>
      </dl>
      <div className="market-preview-grid">
        <div className="market-preview-chart">
          <div
            className="compact-switch"
            role="group"
            aria-label="Featured price series"
          >
            <button
              disabled={!market.underlying}
              aria-pressed={chart === "asset"}
              onClick={() => setChart("asset")}
            >
              {market.underlying?.symbol ?? "Underlying"} price
            </button>
            <button
              aria-pressed={chart === "market"}
              onClick={() => setChart("market")}
            >
              Market ({side})
            </button>
          </div>
          {chart === "asset" ? (
            <Underlyings market={market} featured />
          ) : (
            <ProbabilityChart
              network={network}
              outcome={market.id}
              side={0}
              label={side}
              event={live.event}
              state={live.state}
              warning={warning ?? undefined}
            />
          )}
        </div>
        <div className="market-preview-depth">
          <div
            className="compact-switch"
            role="group"
            aria-label="Featured market activity"
          >
            <button
              aria-pressed={depth === "book"}
              onClick={() => setDepth("book")}
            >
              Order book
            </button>
            <button
              aria-pressed={depth === "trades"}
              onClick={() => setDepth("trades")}
            >
              Recent trades
            </button>
          </div>
          {depth === "trades" ? (
            activity?.trades ? (
              <Executions data={activity} />
            ) : (
              <p className="small-note">Recent executions unavailable.</p>
            )
          ) : (
            <>
              <p className="small-note">
                {fresh
                  ? "Live"
                  : upstream
                    ? "Snapshot or stale"
                    : "Historical snapshot"}{" "}
                · {side}{" "}
                {upstream &&
                  (live.event?.data
                    ? "· Hyperliquid stream"
                    : native
                      ? "· Elysium preview"
                      : "· Hyperliquid")}
                {native?.data && (
                  <span>
                    {" "}
                    · Elysium spot {native.data.spotPx} · sequencer pin{" "}
                    {native.provenance?.snapshot?.coreHeight} at{" "}
                    {native.data.time} ms
                  </span>
                )}
              </p>
              {book && (book.bids.length || book.asks.length) ? (
                <table className="preview-book">
                  <thead>
                    <tr>
                      <th scope="col">Side</th>
                      <th scope="col">Price</th>
                      <th scope="col">Shares</th>
                    </tr>
                  </thead>
                  <tbody>
                    {[
                      ...book.asks
                        .slice(0, 5)
                        .reverse()
                        .map((level) => ({ ...level, side: "Ask" })),
                      ...book.bids
                        .slice(0, 5)
                        .map((level) => ({ ...level, side: "Bid" })),
                    ].map((level) => (
                      <tr
                        key={level.side + level.price}
                        data-book-side={level.side}
                      >
                        <td>{level.side}</td>
                        <td title={level.price}>{level.price}</td>
                        <td title={level.quantity}>
                          {compact(level.quantity)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              ) : (
                <p className="small-note">Order book unavailable.</p>
              )}
            </>
          )}
        </div>
      </div>
    </section>
  );
}
