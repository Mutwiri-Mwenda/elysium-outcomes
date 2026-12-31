"use client";
import { useChartWidth } from "@/lib/use-chart-width";
import { useState } from "react";
import {
  bookAnalytics,
  estimateFill,
  quantityFromQuote,
  basisPoints,
  type Book,
} from "@/lib/terminal-math";
export function DepthAnalytics({
  book,
  direction = "buy",
  quote = "quote units",
}: {
  book?: Book;
  direction?: string;
  quote?: string;
}) {
  const { ref: depthRef, width } = useChartWidth(!!book);
  const [hover, setHover] = useState<{
    price: string;
    quantity: string;
    side: string;
  }>();
  const [amount, setAmount] = useState("100");
  if (!book)
    return (
      <section className="panel">
        <h2>Displayed depth</h2>
        <p className="small-note">Awaiting an order-book observation.</p>
      </section>
    );
  let analytics;
  try {
    analytics = bookAnalytics(book);
  } catch {
    return (
      <section className="panel">
        Depth unavailable for this observation.
      </section>
    );
  }
  const { bids, asks } = analytics;
  const quantities = [...bids, ...asks].map((l) =>
    Number(l.cumulativeQuantity),
  );
  const actualMaximum = Math.max(0, ...quantities);
  const maximum = actualMaximum > 0 ? actualMaximum : 1;
  const levels = [
    ...bids.map((l) => ({ ...l, side: "Bid" })),
    ...asks.map((l) => ({ ...l, side: "Ask" })),
  ];
  const px = (p: string) => 55 + Number(p) * (width - 80),
    py = (q: string) => 230 - (Number(q) / maximum) * 180;
  const path = (rows: typeof bids) =>
    rows
      .map(
        (l, i) => `${i ? "L" : "M"}${px(l.price)},${py(l.cumulativeQuantity)}`,
      )
      .join(" ");
  const quantity = quantityFromQuote(
    amount,
    direction === "buy" ? asks[0]?.price || "" : bids[0]?.price || "",
  );
  const fill = quantity ? estimateFill(book, direction, quantity) : null;
  const curve = ["25", "100", "250", "500", "1000", "2500"].map((value) => {
    const q = quantityFromQuote(
      value,
      direction === "buy" ? asks[0]?.price || "" : bids[0]?.price || "",
    );
    const fill = q ? estimateFill(book, direction, q) : null;
    return { amount: value, fill };
  });
  const maximumSlippage = Math.max(
    1,
    ...curve.map((p) => Number(p.fill?.slippageBps || 0)),
  );
  const cx = (i: number) => 55 + (i / 5) * (width - 80);
  const cy = (bps: string) => 125 - (Number(bps) / maximumSlippage) * 95;
  const curvePath = curve
    .filter((p) => p.fill?.slippageBps !== undefined)
    .map(
      (p, i) =>
        `${i ? "L" : "M"}${cx(curve.indexOf(p))},${cy(p.fill!.slippageBps!)}`,
    )
    .join(" ");
  return (
    <>
      <section
        className="panel depth-panel"
        aria-label="Cumulative displayed depth"
      >
        <div className="panel-heading">
          <h2>Displayed market depth</h2>
          <span className="eyebrow">SINGLE OUTCOME · SHARES</span>
        </div>
        <p className="small-note">
          Best bid {bids[0]?.price ?? "Unavailable"} · Best ask{" "}
          {asks[0]?.price ?? "Unavailable"} · Dashed line: midpoint
        </p>
        <div ref={depthRef}>
          <svg
            viewBox={`0 0 ${width} 270`}
            role="img"
            aria-label="Bid and ask cumulative quantity by price"
          >
            <line
              x1="55"
              x2={width - 20}
              y1="230"
              y2="230"
              stroke="var(--line)"
            />
            {[0, 0.25, 0.5, 0.75, 1].map((p) => (
              <g key={p}>
                <line
                  x1={px(String(p))}
                  x2={px(String(p))}
                  y1="30"
                  y2="230"
                  stroke="var(--line)"
                  strokeDasharray="2 6"
                />
                <text
                  x={px(String(p))}
                  y="254"
                  fill="var(--muted)"
                  fontSize="12"
                >
                  {p}
                </text>
              </g>
            ))}
            <text x="5" y="25" fill="var(--muted)" fontSize="12">
              {levels.length
                ? `${actualMaximum.toLocaleString(undefined, { maximumSignificantDigits: 5 })} shares`
                : "No displayed depth"}
            </text>
            <path
              d={path(bids)}
              stroke="var(--bid)"
              strokeWidth="2"
              fill="none"
            />
            <path
              d={path(asks)}
              stroke="var(--ask)"
              strokeWidth="2"
              fill="none"
            />
            {book.midpoint && !analytics.crossed && (
              <line
                x1={px(book.midpoint)}
                x2={px(book.midpoint)}
                y1="20"
                y2="230"
                stroke="var(--muted)"
                strokeDasharray="4 4"
              />
            )}
            {levels.map((l, i) => (
              <circle
                key={l.side + ":" + l.price + ":" + i}
                cx={px(l.price)}
                cy={py(l.cumulativeQuantity)}
                r="5"
                fill={l.side === "Bid" ? "var(--bid)" : "var(--ask)"}
                tabIndex={0}
                aria-label={`${l.side} ${l.price}, cumulative ${l.cumulativeQuantity} shares`}
                onFocus={() =>
                  setHover({
                    price: l.price,
                    quantity: l.cumulativeQuantity,
                    side: l.side,
                  })
                }
                onPointerEnter={() =>
                  setHover({
                    price: l.price,
                    quantity: l.cumulativeQuantity,
                    side: l.side,
                  })
                }
                onPointerDown={() =>
                  setHover({
                    price: l.price,
                    quantity: l.cumulativeQuantity,
                    side: l.side,
                  })
                }
              >
                <title>
                  {l.side} {l.price} · {l.cumulativeQuantity} shares
                </title>
              </circle>
            ))}
          </svg>
        </div>
        <p className="small-note depth-tooltip">
          {hover
            ? `${hover.side} ${hover.price} · ${hover.quantity} cumulative shares`
            : levels.length
              ? "Focus or touch a price level to inspect exact depth."
              : "No displayed liquidity."}
        </p>
        <p className="small-note">
          Displayed quantities only; complementary books are not combined.
        </p>
      </section>
      <section className="panel quality-panel" aria-label="Execution quality">
        <div className="panel-heading">
          <h2>Execution quality</h2>
          <span className="outline-tag">Snapshot estimate</span>
        </div>
        <div className="quality-grid">
          {[
            ["Spread", book.spread],
            [
              "Relative spread",
              basisPoints(book.relativeSpread)
                ? basisPoints(book.relativeSpread) + " bps"
                : undefined,
            ],
            ["Bid notional", analytics.bidNotional + " " + quote],
            ["Ask notional", analytics.askNotional + " " + quote],
            [
              "Book imbalance",
              analytics.imbalance === undefined
                ? undefined
                : analytics.imbalance + "%",
            ],
            [
              "Largest level share",
              analytics.concentration === undefined
                ? undefined
                : analytics.concentration + "%",
            ],
          ].map(([label, value]) => (
            <div key={label}>
              <span>{label}</span>
              <strong>{value ?? "Unavailable"}</strong>
            </div>
          ))}
        </div>
        <p className="small-note">
          Imbalance compares displayed quantities; it is not a predictive
          signal.
        </p>
        <div
          className="size-presets"
          role="group"
          aria-label="Illustrative execution size"
        >
          {["25", "100", "250", "500", "1000", "2500"].map((value) => (
            <button
              key={value}
              aria-pressed={amount === value}
              onClick={() => setAmount(value)}
            >
              {value}
            </button>
          ))}
        </div>
        <p className="small-note">
          Illustrative {direction} size: {amount} {quote}. Requested shares use
          the current best price. Spread cost is half the bid–ask gap times
          filled shares. Slippage measures additional price movement from the
          best available quote to the estimated VWAP.
        </p>
        <div className="quality-grid fill-metrics">
          {[
            ["Estimated VWAP", fill?.vwap],
            [
              "Spread cost",
              fill?.spreadCost === undefined
                ? undefined
                : fill.spreadCost + " " + quote,
            ],
            [
              "Slippage",
              fill?.slippageBps === undefined
                ? undefined
                : fill.slippageBps + " bps",
            ],
            ["Displayed fill", fill?.filled],
            ["Unfilled shares", fill?.unfilled],
          ].map(([label, value]) => (
            <div key={label}>
              <span>{label}</span>
              <strong>{value ?? "Unavailable"}</strong>
            </div>
          ))}
        </div>
        <p className="small-note" role="status">
          {analytics.crossed
            ? "Crossed book: execution estimates unavailable."
            : fill?.partial
              ? "Insufficient displayed liquidity · partial-fill estimate only."
              : "Unconstrained displayed-depth reference, not an executable market order. Fees are unknown."}
        </p>
        <div
          className="slippage-curve"
          aria-label="Slippage by illustrative size"
        >
          {["25", "100", "250", "500", "1000", "2500"].map((value) => {
            const q = quantityFromQuote(
              value,
              direction === "buy" ? asks[0]?.price || "" : bids[0]?.price || "",
            );
            const f = q ? estimateFill(book, direction, q) : null;
            return (
              <div key={value}>
                <span>{value}</span>
                <b>
                  {f?.slippageBps === undefined ? "—" : f.slippageBps + " bps"}
                </b>
                <small>{f?.partial ? "Partial" : "Displayed"}</small>
              </div>
            );
          })}
        </div>
      </section>
    </>
  );
}
