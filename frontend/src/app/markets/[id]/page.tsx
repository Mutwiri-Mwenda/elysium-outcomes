"use client";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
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
import { OrderDraft } from "@/components/order-draft";
import {
  read,
  marketSchema,
  bookSchema,
  settlementSchema,
  title,
} from "@/lib/api";
export default function Detail() {
  const { id } = useParams<{ id: string }>();
  const { network } = useNetwork();
  const [side, setSide] = useState(0);
  const [settleId, setSettleId] = useState(id);
  const [loadSettlement, setLoadSettlement] = useState(false);
  const markets = useQuery({
    queryKey: ["markets", network],
    queryFn: ({ signal }) =>
      read(`/api/markets?network=${network}`, z.array(marketSchema), signal),
  });
  const market = markets.data?.data.find((m) => m.id === id);
  const book = useQuery({
    queryKey: ["book", network, id, side],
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
  const b = book.data?.data;
  return (
    <div className="workspace detail">
      <Link className="back" href="/markets">
        <ArrowLeft size={15} /> All markets
      </Link>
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
          <div className="detail-layout">
            <section>
              <div className="panel">
                <div className="panel-heading">
                  <h2>Order book</h2>
                  <span className="eyebrow">SINGLE-SIDE SNAPSHOT</span>
                </div>
                <div
                  className="side-tabs"
                  role="group"
                  aria-label="Outcome side"
                >
                  {market.sides.map((label, i) => (
                    <button
                      key={i}
                      aria-pressed={side === i}
                      onClick={() => setSide(i)}
                    >
                      {label}
                      <span>Side {i}</span>
                    </button>
                  ))}
                </div>
                {book.isLoading ? (
                  <Loading />
                ) : book.error ? (
                  <ErrorState retry={() => book.refetch()} />
                ) : !b ? (
                  <div className="empty">
                    <BookOpen />
                    <h3>No snapshot returned.</h3>
                    <p>This observation supplies no book.</p>
                  </div>
                ) : (
                  <>
                    <div className="book-metrics">
                      {[
                        ["Best bid", b.bestBid],
                        ["Best ask", b.bestAsk],
                        ["Midpoint", b.midpoint],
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
                    <div className="spread-strip">
                      <span>
                        Absolute spread <b>{b.spread ?? "Unavailable"}</b>
                      </span>
                      <span>
                        Relative spread{" "}
                        <b>{b.relativeSpread ?? "Unavailable"}</b>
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
                          <div className="table-scroll">
                            <table>
                              <thead>
                                <tr>
                                  <th>Price</th>
                                  <th>Quantity</th>
                                  <th>Orders</th>
                                </tr>
                              </thead>
                              <tbody>
                                {(rows as NonNullable<typeof b>["bids"]).map(
                                  (r, i) => (
                                    <tr key={i}>
                                      <td
                                        className={
                                          label === "Bids" ? "bid" : "ask"
                                        }
                                      >
                                        {r.price}
                                      </td>
                                      <td>{r.quantity}</td>
                                      <td>{r.orders}</td>
                                    </tr>
                                  ),
                                )}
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
                      Wire timestamp {b.time}. Complementary books may expose
                      shared liquidity.
                    </div>
                  </>
                )}
                {book.data && <Provenance {...book.data} />}
              </div>
              <div className="panel metadata">
                <h2>Market definition</h2>
                <p className="raw-description">
                  {market.description || "No description reported."}
                </p>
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
              </div>
            </section>
            <aside>
              <div className="execution-panel">
                <span className="eyebrow">NATIVE EXECUTION</span>
                <h2>
                  A new home
                  <br />
                  for your perspective.
                </h2>
                <p>
                  Trading depends on verified asset, liquidity and settlement
                  interoperability.
                </p>
                <button disabled className="button primary">
                  Trading in development <ArrowUpRight size={17} />
                </button>
                <div className="small-note">Read-only experience</div>
                <ExecutionAvailability />
              </div>
              <OrderDraft key={`${network}:${id}:${side}`} network={network} outcome={id} side={side} label={market.sides[side]} />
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
                        <strong>
                          Reported fraction {settlement.data.data.fraction}
                        </strong>
                        <p>Complement {settlement.data.data.complement}</p>
                        <p>{settlement.data.data.details}</p>
                        <span className="small-note">
                          Unauthenticated HTTP report · {network}
                        </span>
                      </>
                    ) : (
                      <p>No report returned. Lifecycle remains unknown.</p>
                    )}
                  </div>
                ) : null}
              </div>
              <div className="chart-placeholder">
                <span>Price history</span>
                <p>Awaiting a verified history source.</p>
              </div>
            </aside>
          </div>
        </>
      )}
    </div>
  );
}
