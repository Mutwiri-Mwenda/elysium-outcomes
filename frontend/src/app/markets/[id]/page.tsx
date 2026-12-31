"use client";
import { outcomeIdentity } from "@/lib/semantics";
import Link from "next/link";
import { useMarketStream } from "@/lib/use-market-stream";
import { Underlyings } from "@/components/underlyings";
import { ProbabilityChart } from "@/components/probability-chart";
import { DepthAnalytics } from "@/components/depth-analytics";
import { QuoteActivity } from "@/components/quote-activity";
import { Executions, useActivity } from "@/components/executions";
import {
  midpointWarning,
  ladder,
  basisPoints,
  type Book,
} from "@/lib/terminal-math";
import { nativeAsset } from "@/lib/native-order";
import { probability } from "@/lib/market-stream";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { ArrowLeft, ArrowUpRight, Clock3, BookOpen } from "lucide-react";
import {
  useNetwork,
  Loading,
  ErrorState,
  Provenance,
  ExecutionAvailability,
} from "@/components/shell";
import { Help } from "@/components/ui";
import { useWallet } from "@/components/wallet";
import { Watchlist } from "@/components/watchlist";
import { OrderDraft } from "@/components/order-draft";
import {
  read,
  marketSchema,
  bookSchema,
  settlementSchema,
  title,
  displaySide,
} from "@/lib/api";
export default function Detail() {
  const { id } = useParams<{ id: string }>();
  const { network, setNetwork } = useNetwork();
  const [side, setSide] = useState(0);
  useEffect(() => {
    const q = new URLSearchParams(location.search);
    if (q.get("side") === "0" || q.get("side") === "1")
      setSide(Number(q.get("side")));
    if (q.get("network") === "mainnet" || q.get("network") === "testnet")
      setNetwork(q.get("network")!);
  }, [id, setNetwork]);
  const [direction, setDirection] = useState("buy");
  const [priceRequest, setPriceRequest] = useState<{
    price: string;
    revision: number;
    identity: string;
  }>();
  const wallet = useWallet();
  useEffect(() => {
    setPriceRequest(undefined);
    setDirection("buy");
  }, [network, id, side, wallet.owner, wallet.revision]);
  const [settleId, setSettleId] = useState(id);
  const [loadSettlement, setLoadSettlement] = useState(false);
  const markets = useQuery({
    queryKey: ["markets", network],
    queryFn: ({ signal }) =>
      read(`/api/markets?network=${network}`, z.array(marketSchema), signal),
  });
  const market = markets.data?.data.find((m) => m.id === id);
  const upstream = markets.data?.mode === "upstream" && !!market;
  const activity = useActivity(network, id, side, upstream);
  const snapshot = upstream && !activity.isError ? activity.data : undefined;
  const last = snapshot?.trades?.[0];
  const tied = snapshot?.multipleLatestPrices;
  const currentSettlement = useQuery({
    queryKey: ["settlement", network, id],
    enabled: upstream,
    retry: false,
    refetchInterval: 60000,
    queryFn: ({ signal }) =>
      read(
        `/api/markets/${id}/settlement?network=${network}`,
        settlementSchema,
        signal,
      ),
  });
  const live = useMarketStream(
    network,
    id,
    side,
    markets.data?.mode === "upstream" && !!market,
  );
  const book = useQuery({
    queryKey: ["book", network, id, side],
    refetchInterval:
      markets.data?.mode === "upstream" &&
      !live.event?.data &&
      ["unavailable", "failed"].includes(live.state)
        ? 15000
        : false,
    queryFn: ({ signal }) =>
      read(
        `/api/markets/${id}/book/${side}?network=${network}`,
        bookSchema,
        signal,
      ),
  });
  const settlement = useQuery({
    queryKey: ["settlement", network, settleId],
    queryFn: ({ signal }) =>
      read(
        `/api/markets/${settleId}/settlement?network=${network}`,
        settlementSchema,
        signal,
      ),
    enabled: loadSettlement,
  });
  const native =
    book.data?.provenance?.provider === "elysium" ? book.data : undefined;
  const b = live.event?.data ?? book.data?.data;
  const report =
    currentSettlement.data?.data?.id === id
      ? currentSettlement.data
      : settlement.data?.data?.id === id
        ? settlement.data
        : undefined;
  const settled = !!report || market?.status === "reported-settled";
  const fresh =
    live.state === "live" && !!live.event?.fresh && !!live.event.data;
  const warning = b ? midpointWarning(b, fresh && !settled) : undefined;
  const bookLabel = live.event?.data
    ? live.state
    : native
      ? "Elysium preview"
      : markets.data?.mode === "fixture"
        ? "Historical snapshot"
        : `REST snapshot · ${live.state}`;
  const draftIdentity = `${network}:${id}:${side}:${wallet.owner}:${wallet.revision}`;
  const bookRows = (rows: NonNullable<typeof b>["bids"], bid: boolean) => {
    try {
      return ladder(rows, bid ? "bid" : "ask");
    } catch {
      return rows.map((r) => ({
        ...r,
        cumulativeQuantity: "Unavailable",
        cumulativeNotional: "Unavailable",
      }));
    }
  };
  return (
    <div className="workspace detail terminal">
      <Link className="back" href="/markets">
        <ArrowLeft size={15} /> All markets
      </Link>
      <a className="terminal-quicktrade" href="#trade-ticket">
        Prepare an order ↗
      </a>
      {markets.isLoading ? (
        <Loading />
      ) : markets.error ? (
        <ErrorState retry={() => markets.refetch()} />
      ) : !market ? (
        <div className="empty">
          <h1>Definition unavailable</h1>
          <p>
            This outcome is absent from the selected metadata capture.
            Historical reports may still exist.
          </p>
          {/^(0|[1-9]\d{0,18})$/.test(id) && (
            <ProbabilityChart
              key={`${network}:${id}:unavailable`}
              network={network}
              outcome={id}
              side={0}
              label={`Outcome ${id} · side 0 (definition unavailable)`}
              state="unavailable"
            />
          )}
        </div>
      ) : (
        <>
          <div className="detail-heading">
            <div className="market-emblem large">↗</div>
            <div>
              <div className="eyebrow">
                {market.category} / OUTCOME {id}
              </div>
              <h1>{title(market)}</h1>
              <p>{market.name}</p>
            </div>
            <span className="outline-tag">
              {markets.data?.mode === "fixture"
                ? "Historical definition"
                : "Observed definition"}
            </span>
          </div>
          <div className="terminal-statusline">
            <Watchlist
              markets={[market]}
              selection={{ id, side }}
              live={upstream}
            />
            <span>{network}</span>
            <span>
              Market status:{" "}
              {settled
                ? report?.provenance?.provider === "elysium"
                  ? "Elysium settlement observed"
                  : "HTTP-reported settlement"
                : fresh && b?.bookState !== "empty"
                  ? "Active book observed"
                  : upstream
                    ? "Trading status unconfirmed"
                    : "Definition observed"}
            </span>
            <span>
              Resolution deadline:{" "}
              {market.resolutionDeadline
                ? market.resolutionDeadline.replace(
                    /^(....)(..)(..)-(..)(..)$/,
                    "$1-$2-$3 $4:$5 (venue time, zone unspecified)",
                  )
                : "Not reported"}
            </span>
            {market.catalyst && (
              <span>
                {market.catalyst.kind} ·{" "}
                {new Date(market.catalyst.time).toUTCString()}
              </span>
            )}
            <span>
              24h volume ({displaySide(market, market.sides[side])}):{" "}
              {snapshot?.dayNotional && snapshot.volumeAt
                ? snapshot.dayNotional + " " + (market.quote || "quote units")
                : "Unavailable"}
            </span>
            <span>
              Last observed trade:{" "}
              {last && !tied
                ? last.price + " · " + new Date(Number(last.time)).toUTCString()
                : tied
                  ? "Multiple prices at latest timestamp"
                  : "Unavailable"}
            </span>
            <span>Open interest: Unavailable for outcome tokens</span>
          </div>
          <div className="detail-layout">
            <section className="terminal-main">
              <ProbabilityChart
                key={`${network}:${id}:${side}`}
                network={network}
                outcome={id}
                side={side}
                label={displaySide(market, market.sides[side])}
                warning={warning}
                event={live.event}
                state={live.state}
                related={markets.data?.data
                  .filter(
                    (m) =>
                      m.id !== id &&
                      m.groups.some((g) => market.groups.includes(g)),
                  )
                  .map((m) => ({
                    id: m.id,
                    label: title(m) + " · " + m.sides[0],
                  }))}
              />

              <div className="panel">
                <div className="panel-heading">
                  <h2>Order book</h2>
                  <span className="eyebrow">
                    {live.state === "live" ? "LIVE ORDER BOOK" : "ORDER BOOK"}
                  </span>
                </div>
                <div
                  className="side-tabs"
                  role="group"
                  aria-label="Outcome side"
                >
                  {market.sides.map((label, i) => (
                    <button
                      key={i}
                      data-outcome={outcomeIdentity(displaySide(market, label))}
                      aria-pressed={side === i}
                      onClick={() => setSide(i)}
                    >
                      {displaySide(market, label)}
                      <span>Side {i}</span>
                    </button>
                  ))}
                </div>
                {native?.data && (
                  <p className="small-note">
                    Elysium spot snapshot {native.data.spotPx} ·
                    sequencer-attested pin{" "}
                    {native.provenance?.snapshot?.coreHeight} at{" "}
                    {native.data.time} ms
                  </p>
                )}
                {book.isLoading && !b ? (
                  <Loading />
                ) : book.error && !b ? (
                  <ErrorState retry={() => book.refetch()} />
                ) : !b ? (
                  <div className="empty">
                    <BookOpen />
                    <h3>No snapshot returned.</h3>
                    <p>This observation supplies no book.</p>
                  </div>
                ) : (
                  <>
                    <p
                      className="small-note"
                      role="status"
                      data-testid="market-stream-status"
                    >
                      {bookLabel}
                      {live.age !== undefined && live.event?.data
                        ? ` · received ${live.age}s ago`
                        : ""}{" "}
                      · {network}
                    </p>
                    {warning && <p role="status">{warning}</p>}
                    <div className="book-metrics">
                      {[
                        ["Best bid", b.bestBid],
                        ["Best ask", b.bestAsk],
                        [
                          "Midpoint",
                          b.bookState === "crossed" ? undefined : b.midpoint,
                        ],
                        [
                          "Implied probability",
                          b.bookState === "crossed"
                            ? undefined
                            : probability(b.midpoint),
                        ],
                      ].map(([label, value]) => (
                        <div key={label}>
                          <span>
                            {label}
                            {label === "Midpoint" && (
                              <Help>
                                Indicative arithmetic mean of the best bid and
                                ask.
                              </Help>
                            )}
                          </span>
                          <strong>{value ?? "Unavailable"}</strong>
                        </div>
                      ))}
                    </div>
                    <p className="small-note">
                      {b.bookState === "crossed"
                        ? "Crossed book · indicative prices may be inconsistent"
                        : b.bookState === "empty"
                          ? "Empty book"
                          : b.bookState === "one-sided"
                            ? "One-sided book · midpoint unavailable"
                            : ""}
                    </p>
                    <div className="spread-strip">
                      <span>
                        Absolute spread <b>{b.spread ?? "Unavailable"}</b>
                      </span>
                      <span>
                        Relative spread{" "}
                        <b>{b.relativeSpread ?? "Unavailable"}</b>{" "}
                        <span>
                          {basisPoints(b.relativeSpread)
                            ? `(${basisPoints(b.relativeSpread)} bps)`
                            : ""}
                        </span>
                        <Help>
                          Spread divided by midpoint, rounded half-even to six
                          fractional digits.
                        </Help>
                      </span>
                    </div>
                    <div className="book-tables">
                      {[
                        ["Bids", b.bids],
                        ["Asks", b.asks],
                      ].map(([label, rows]) => (
                        <div key={String(label)}>
                          <h3>
                            {String(label)}
                            <span>{b.coin}</span>
                          </h3>
                          <div
                            className="table-scroll"
                            tabIndex={0}
                            role="region"
                            aria-label="Order book levels"
                          >
                            <table>
                              <thead>
                                <tr>
                                  <th>Price</th>
                                  <th>Quantity</th>
                                  <th>Orders</th>
                                  <th>Cumulative</th>
                                </tr>
                              </thead>
                              <tbody>
                                {bookRows(
                                  rows as NonNullable<typeof b>["bids"],
                                  label === "Bids",
                                ).map((r, i) => (
                                  <tr key={i}>
                                    <td
                                      className={
                                        label === "Bids" ? "bid" : "ask"
                                      }
                                    >
                                      <button
                                        className="book-price"
                                        aria-label={`Use ${label === "Bids" ? "bid" : "ask"} price ${r.price}`}
                                        onClick={() =>
                                          setPriceRequest({
                                            price: r.price,
                                            revision: Date.now(),
                                            identity: draftIdentity,
                                          })
                                        }
                                      >
                                        {r.price}
                                      </button>
                                    </td>
                                    <td>{r.quantity}</td>
                                    <td>{r.orders}</td>
                                    <td className="cumulative-cell">
                                      <span
                                        className="depth-bar"
                                        style={{
                                          width: `${Math.min(100, (Number(r.cumulativeQuantity) / Math.max(1, Number(bookRows(rows as NonNullable<typeof b>["bids"], label === "Bids").at(-1)?.cumulativeQuantity || 1))) * 100)}%`,
                                        }}
                                      />
                                      {r.cumulativeQuantity}
                                    </td>
                                  </tr>
                                ))}
                              </tbody>
                            </table>
                            {rows.length === 0 && (
                              <p className="small-note">Empty side</p>
                            )}
                          </div>
                        </div>
                      ))}
                    </div>
                    <div className="depth-row">
                      <span>
                        Bid quantity depth <b>{b.bidDepth ?? "Unavailable"}</b>
                      </span>
                      <span>
                        Bid notional depth{" "}
                        <b>
                          {b.bidNotional ?? "Unavailable"} {market.quote ?? ""}
                        </b>
                      </span>
                    </div>
                    <div className="small-note">
                      {native && !live.event?.data
                        ? "Pin time"
                        : "Wire timestamp"}{" "}
                      {b.time}. Complementary books may expose shared liquidity.
                    </div>
                  </>
                )}
                {live.event?.data ? (
                  <p className="small-note">
                    Hyperliquid WebSocket observation · {network} · source time{" "}
                    {live.event.data.time}. Indicative market data.
                  </p>
                ) : (
                  book.data && <Provenance {...book.data} />
                )}
              </div>
              <Underlyings market={market} />
              <DepthAnalytics
                key={`${network}:${id}:${side}`}
                book={b as Book | undefined}
                direction={direction}
                quote={market.quote || "quote units"}
              />
              {snapshot && <Executions data={snapshot} />}
              <QuoteActivity
                key={`${network}:${id}:${side}`}
                book={b as Book | undefined}
                mode={markets.data?.mode}
              />
              <div className="panel metadata">
                <h2>Market rules &amp; resolution</h2>
                <p>{title(market)}</p>
                <p>
                  Fee scale {market.feeScale ?? "unreported"} · Deployer scale{" "}
                  {market.deployerFeeScale ?? "unreported"}
                </p>
                <p className="small-note">
                  Hyperliquid charges outcome trading fees on closing or
                  settlement. Opening a position carries no protocol trading
                  fee. Scales are multipliers. Actual charges depend on the
                  account and execution.{" "}
                  <a
                    className="text-link"
                    href="https://hyperliquid.gitbook.io/hyperliquid-docs/trading/fees"
                  >
                    Fee rules
                  </a>
                </p>
                <dl className="market-rule-fields">
                  {market.description
                    .split("|")
                    .filter(Boolean)
                    .map((field, i) => {
                      const split = field.indexOf(":");
                      const key =
                        split < 0 ? "Description" : field.slice(0, split);
                      const value = split < 0 ? field : field.slice(split + 1);
                      const labels: Record<string, string> = {
                        perp: "Reference asset",
                        threshold: "Reported threshold",
                        priceDescription: "Reference price",
                        time: "Reported template time",
                        seconds: "Reported sampling window",
                        participant: "Participant",
                      };
                      return (
                        <div key={i}>
                          <dt>{labels[key] || key}</dt>
                          <dd>{value || "Not reported"}</dd>
                        </div>
                      );
                    })}
                </dl>
                <details>
                  <summary>Original definition text</summary>
                  <p className="raw-description">
                    {market.description || "No description reported."}
                  </p>
                </details>
                <dl>
                  <div>
                    <dt>Quote asset</dt>
                    <dd>
                      {market.quote === undefined
                        ? "Not reported"
                        : market.quote === null
                          ? "Explicit null"
                          : market.quote}
                    </dd>
                  </div>
                  <div>
                    <dt>Question associations</dt>
                    <dd>
                      {market.groups.length
                        ? market.groups.join(", ")
                        : "No reference in this snapshot"}
                    </dd>
                  </div>
                </dl>
                <details>
                  <summary>Native identity &amp; data provenance</summary>
                  <dl>
                    {[
                      ["Native outcome", id],
                      ["Selected side", `${side} · ${market.sides[side]}`],
                      ["Side encoding", `${BigInt(id) * 10n + BigInt(side)}`],
                      [
                        "HyperCore asset",
                        nativeAsset(id, side) || "Unavailable",
                      ],
                      ["Quote asset", market.quote || "Not reported"],
                      ["Data provider", "Hyperliquid"],
                      ["Execution provider", "Hyperliquid fallback"],
                      ["Source timestamp", b?.time || "Unavailable"],
                    ].map(([name, value]) => (
                      <div key={name}>
                        <dt>{name}</dt>
                        <dd>{value}</dd>
                      </div>
                    ))}
                  </dl>
                </details>
                {market.groups.length > 0 && (
                  <nav aria-label="Related question outcomes">
                    <h3>Related definitions</h3>
                    {markets.data?.data
                      .filter(
                        (m) =>
                          m.id !== id &&
                          m.groups.some((g) => market.groups.includes(g)),
                      )
                      .slice(0, 8)
                      .map((m) => (
                        <Link
                          key={m.id}
                          className="text-link"
                          href={`/markets/${m.id}`}
                        >
                          {title(m)}
                        </Link>
                      ))}
                  </nav>
                )}
              </div>
              <div className="panel settlement">
                <div className="panel-heading">
                  <h2>Settlement report</h2>
                  <Clock3 size={17} />
                </div>
                <p>Inspect a historical HTTP observation.</p>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    setLoadSettlement(true);
                    settlement.refetch();
                  }}
                >
                  <label htmlFor="settlement-id">Outcome ID</label>
                  <div className="inline-form">
                    <input
                      id="settlement-id"
                      inputMode="numeric"
                      pattern="[0-9]+"
                      value={settleId}
                      onChange={(e) => {
                        setSettleId(e.target.value);
                        setLoadSettlement(false);
                      }}
                    />
                    <button className="button secondary">Look up</button>
                  </div>
                </form>
                <button
                  className="text-link"
                  onClick={() => {
                    setSettleId(network === "mainnet" ? "29900" : "17208");
                    setLoadSettlement(true);
                  }}
                >
                  Load historical example <ArrowUpRight size={12} />
                </button>
                {settlement.isFetching ? (
                  <Loading />
                ) : settlement.error ? (
                  <p role="alert" className="small-note">
                    Report unavailable in this source.
                  </p>
                ) : settlement.data ? (
                  <div className="settlement-result">
                    {settlement.data.data ? (
                      <>
                        {settlement.data.data.fraction !== undefined && (
                          <>
                            {" "}
                            <strong>
                              Reported fraction {settlement.data.data.fraction}
                            </strong>
                            <p>Complement {settlement.data.data.complement}</p>
                          </>
                        )}
                        <p>{settlement.data.data.details}</p>
                        <p>
                          HIP-4 settlement converts shares automatically. This
                          report cannot confirm an account credit.
                        </p>
                        <span className="small-note">
                          {settlement.data.provenance?.provider === "elysium"
                            ? `Elysium · sequencer pin ${settlement.data.provenance.snapshot?.coreHeight} · ${settlement.data.provenance.sourceTimestamp} ms`
                            : "Unauthenticated HTTP report"}{" "}
                          · {network}
                        </span>
                      </>
                    ) : (
                      <p>
                        {settlement.data.provenance?.outcomeStatus === 1
                          ? "Active at Elysium pin " +
                            settlement.data.provenance.snapshot?.coreHeight
                          : "No report returned. Lifecycle remains unknown."}
                      </p>
                    )}
                  </div>
                ) : null}
              </div>
            </section>
            <aside
              className="terminal-sidebar"
              id="trade-ticket"
              aria-label="Order entry"
              tabIndex={-1}
            >
              <div className="terminal-order-heading">
                <span className="eyebrow">YOUR ORDER</span>
                <h2>Limit order</h2>
                <div
                  className="side-tabs"
                  role="group"
                  aria-label="Order outcome"
                >
                  {market.sides.map((label, i) => (
                    <button
                      key={i}
                      data-outcome={outcomeIdentity(displaySide(market, label))}
                      aria-pressed={side === i}
                      onClick={() => setSide(i)}
                    >
                      {displaySide(market, label)}
                    </button>
                  ))}
                </div>
              </div>
              <OrderDraft
                key={`${network}:${id}:${side}:${wallet.owner}:${wallet.revision}`}
                network={network}
                outcome={id}
                side={side}
                label={displaySide(market, market.sides[side])}
                settled={settled}
                grouped={
                  market.questions.length > 0 || market.groups.length > 0
                }
                quoteAsset={market.quote || undefined}
                book={b as Book | undefined}
                freshness={bookLabel}
                settlementFraction={
                  side === 0 ? report?.data?.fraction : report?.data?.complement
                }
                onDirectionChange={setDirection}
                priceRequest={
                  priceRequest?.identity === draftIdentity
                    ? priceRequest
                    : undefined
                }
              />

              <div className="panel terminal-availability">
                <ExecutionAvailability />
              </div>
            </aside>
          </div>
        </>
      )}
    </div>
  );
}
