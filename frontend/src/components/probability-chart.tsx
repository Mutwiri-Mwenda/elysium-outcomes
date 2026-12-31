"use client";
import { outcomeIdentity, seriesColour } from "@/lib/semantics";
import { useEffect, useMemo, useState, useId } from "react";
import { decimalAdd } from "@/lib/terminal-math";
import { useChartWidth } from "@/lib/use-chart-width";
import { useQuery } from "@tanstack/react-query";
import {
  parseHistory,
  mergeQuotes,
  type QuotePoint,
} from "@/lib/quote-history";
import type { MarketEvent } from "@/lib/market-stream";
import { probability } from "@/lib/market-stream";
const windows = [
  ["15M", "15m", 900000],
  ["1H", "1h", 3600000],
  ["4H", "4h", 14400000],
  ["1D", "1d", 86400000],
  ["7D", "7d", 604800000],
  ["30D", "30d", 2592000000],
  ["ALL", "all", 2592000000],
] as const;
export function ProbabilityChart({
  network,
  outcome,
  side,
  label,
  event,
  state,
  warning,
  related = [],
}: {
  network: string;
  outcome: string;
  side: number;
  label: string;
  event?: MarketEvent;
  state: string;
  warning?: string;
  related?: { id: string; label: string }[];
}) {
  const { ref: canvasRef, width } = useChartWidth();
  const primaryColour = seriesColour(label, `${network}:${outcome}:${side}`);

  const [sourceChoice, setSourceChoice] = useState("auto");
  const [comparison, setComparison] = useState("");
  const comparisonColour = seriesColour(
    related.find((r) => r.id === comparison)?.label || "related",
    `${network}:${comparison}`,
    true,
    primaryColour,
  );
  const [range, setRange] = useState("1h");
  const [cursor, setCursor] = useState<number>();
  const [observed, setObserved] = useState<QuotePoint[]>([]);
  const gradient = useId().replace(/:/g, "");
  const identity = `${network}:${outcome}:${side}`;
  const history = useQuery({
    queryKey: ["history", identity, range],
    queryFn: async ({ signal }) => {
      const response = await fetch(
        `/api/markets/${outcome}/book/${side}/history?network=${network}&range=${range}`,
        { signal },
      );
      if (!response.ok) throw Error("History unavailable");
      return parseHistory(await response.json(), network, outcome, side);
    },
    refetchInterval: 30000,
  });
  const comparisonHistory = useQuery({
    queryKey: ["history-comparison", network, comparison, range],
    enabled: comparison !== "",
    queryFn: async ({ signal }) => {
      const response = await fetch(
        `/api/markets/${comparison}/book/0/history?network=${network}&range=${range}`,
        { signal },
      );
      if (!response.ok) throw Error("Comparison unavailable");
      return parseHistory(await response.json(), network, comparison, 0);
    },
  });
  useEffect(() => {
    if (!event?.data || !event.receivedAt || !event.fresh || state !== "live")
      return;
    const b = event.data;
    const p: QuotePoint = {
      network: event.network,
      encoding: event.encoding,
      coin: event.coin,
      time: b.time,
      receivedAt: event.receivedAt,
      bestBid: b.bestBid,
      bestAsk: b.bestAsk,
      midpoint: b.bookState === "crossed" ? undefined : b.midpoint,
      spread: b.spread,
      bidDepth: b.bidDepth || "0",
      askDepth: b.askDepth || "0",
      bookState: (b.bookState || "two-sided") as QuotePoint["bookState"],
    };
    setObserved((old) =>
      old.at(-1)?.time === p.time ? old : [...old, p].slice(-2048),
    );
  }, [event, state]);
  const end = Date.now();
  const duration = windows.find((w) => w[1] === range)![2];
  const points = useMemo(
    () =>
      mergeQuotes(
        history.data?.points || [],
        observed,
        end - duration,
        end,
        Number(history.data?.interval || 5000),
      ),
    [history.data, observed, end, duration],
  );
  const nativeMode =
    sourceChoice === "native" ||
    (sourceChoice === "auto" &&
      history.data?.preferredSource === "hyperliquid_native");
  const chartPoints: { time: string; value?: string }[] = nativeMode
    ? (history.data?.native?.candles || []).map((c) => ({
        time: c.time,
        value: c.close,
      }))
    : points.map((p) => ({ time: p.time, value: p.midpoint }));
  const eligible = chartPoints.filter(
    (p) =>
      p.value !== undefined && Number(p.value) >= 0 && Number(p.value) <= 1,
  );
  const start =
    range === "all" && chartPoints.length
      ? Number(chartPoints[0].time)
      : end - duration;
  const x = (t: string) =>
    58 + ((Number(t) - start) / Math.max(1, end - start)) * (width - 80);
  const y = (p: string) => 245 - Number(p) * 210;
  let path = "";
  let previous: { time: string; value?: string } | undefined;
  const quoteGap = Math.max(Number(history.data?.interval || 5000) * 3, 30000);
  const nativeStep =
    (
      {
        "1m": 60000,
        "5m": 300000,
        "15m": 900000,
        "1h": 3600000,
        "4h": 14400000,
        "1d": 86400000,
      } as Record<string, number>
    )[history.data?.native?.candles[0]?.interval || "1m"] || 60000;
  const gap = nativeMode ? nativeStep * 3 : quoteGap;
  for (const p of chartPoints) {
    if (p.value === undefined) {
      previous = undefined;
      continue;
    }
    const freshSegment =
      !previous || Number(p.time) - Number(previous.time) > gap;
    path += `${freshSegment ? "M" : "L"}${x(p.time).toFixed(2)},${y(p.value).toFixed(2)} `;
    previous = p;
  }
  const selected =
    cursor === undefined
      ? eligible.at(-1)
      : eligible[Math.min(cursor, eligible.length - 1)];
  let comparisonPath = "";
  let comparisonPrevious: QuotePoint | undefined;
  const comparisonValues: { time: string; value?: string }[] = nativeMode
    ? (comparisonHistory.data?.native?.candles || []).map((c) => ({
        time: c.time,
        value: c.close,
      }))
    : (comparisonHistory.data?.points || []).map((p) => ({
        time: p.time,
        value: p.midpoint,
      }));
  let previousComparison: { time: string; value?: string } | undefined;
  for (const p of comparisonValues) {
    if (!p.value) {
      previousComparison = undefined;
      continue;
    }
    comparisonPath += `${!previousComparison || Number(p.time) - Number(previousComparison.time) > (nativeMode ? gap : quoteGap) ? "M" : "L"}${x(p.time)},${y(p.value)} `;
    previousComparison = p;
  }
  const source = nativeMode
    ? "Hyperliquid native traded prices"
    : history.data?.kind === "controlled_test"
      ? "Controlled chart fixture"
      : history.data?.kind === "historical_fixture"
        ? "Historical fixture"
        : "Kataret recorded quotes";
  const focusAt = (fraction: number) => {
    if (!eligible.length) return;
    const target = start + Math.max(0, Math.min(1, fraction)) * (end - start);
    let nearest = 0;
    for (let i = 1; i < eligible.length; i++)
      if (
        Math.abs(Number(eligible[i].time) - target) <
        Math.abs(Number(eligible[nearest].time) - target)
      )
        nearest = i;
    setCursor(nearest);
  };

  let overlayPath = "";
  let overlayPrevious: QuotePoint | undefined;
  for (const p of mergeQuotes([], observed, start, end, nativeStep)) {
    if (!p.midpoint) {
      overlayPrevious = undefined;
      continue;
    }
    overlayPath += `${!overlayPrevious || Number(p.time) - Number(overlayPrevious.time) > quoteGap ? "M" : "L"}${x(p.time)},${y(p.midpoint)} `;
    overlayPrevious = p;
  }
  return (
    <section
      className="panel probability-panel"
      aria-label="Historical probability chart"
    >
      <div className="panel-heading">
        <div>
          <span className="eyebrow">INDICATIVE PROBABILITY</span>
          <h2 data-outcome={outcomeIdentity(label)}>{label}</h2>
        </div>
        <div
          className="chart-timeframes"
          role="group"
          aria-label="Chart timeframe"
        >
          {windows.map(([text, value]) => (
            <button
              key={value}
              aria-pressed={range === value}
              onClick={() => {
                setRange(value);
                setCursor(undefined);
              }}
            >
              {text}
            </button>
          ))}
        </div>
      </div>
      {related.length > 0 && (
        <label className="comparison-control">
          Compare independently observed outcome
          <select
            aria-label="Compare outcome history"
            value={comparison}
            onChange={(e) => setComparison(e.target.value)}
          >
            <option value="">No comparison</option>
            {related.slice(0, 8).map((m) => (
              <option key={m.id} value={m.id}>
                {m.label}
              </option>
            ))}
          </select>
          {comparison && (
            <span>
              {comparisonValues.some((p) => p.value)
                ? "Independent series · no complementary probability inferred"
                : "Comparison history unavailable"}
            </span>
          )}
        </label>
      )}
      <div
        className="chart-source-tabs"
        role="group"
        aria-label="Historical price source"
      >
        <button
          aria-pressed={!nativeMode}
          onClick={() => {
            setSourceChoice("quotes");
            setCursor(undefined);
          }}
        >
          Quote midpoint
        </button>
        <button
          aria-pressed={nativeMode}
          onClick={() => {
            setSourceChoice("native");
            setCursor(undefined);
          }}
        >
          Native traded prices
        </button>
      </div>
      <div className="chart-readout">
        <strong
          data-availability={selected?.value ? "available" : "unavailable"}
          data-outcome={outcomeIdentity(label)}
        >
          {selected?.value ? probability(selected.value) : "Unavailable"}
        </strong>
        <span>
          {selected
            ? `${nativeMode ? "Bar opening time" : "Quote source time"}: ${new Date(Number(selected.time)).toISOString().replace("T", " ").replace("Z", " UTC")}`
            : "No observations in this window"}
        </span>
        <span className="outline-tag">{source}</span>
        <span className="current-quote-marker">
          {state === "live"
            ? "Current quote midpoint: "
            : "Last observed midpoint: "}
          {observed.at(-1)?.midpoint
            ? probability(observed.at(-1)!.midpoint)
            : "Unavailable"}
        </span>
      </div>
      {warning && observed.at(-1)?.midpoint && (
        <p className="small-note">{warning}</p>
      )}
      <p className="small-note chart-series-legend">
        <span style={{ color: primaryColour }}>● {label} — primary series</span>
        {comparison && (
          <span style={{ color: comparisonColour }}>
            {" "}
            ◆ {related.find((r) => r.id === comparison)?.label || comparison} —
            independent comparison
          </span>
        )}{" "}
        · dashed overlay, when present: current quote for the same outcome
      </p>
      <div
        ref={canvasRef}
        className="probability-canvas"
        onPointerMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          focusAt((e.clientX - rect.left - 58) / Math.max(1, rect.width - 80));
        }}
        onPointerLeave={() => setCursor(undefined)}
      >
        <svg
          viewBox={`0 0 ${width} 290`}
          role="img"
          aria-label={`${label} ${nativeMode ? "native traded prices" : "quote-derived probability"} from 0 to 100 percent`}
        >
          <defs>
            <linearGradient id={gradient} x1="0" y1="0" x2="0" y2="1">
              <stop stopColor={primaryColour} stopOpacity=".18" />
              <stop offset="1" stopColor={primaryColour} stopOpacity="0" />
            </linearGradient>
          </defs>
          {[0, 0.25, 0.5, 0.75, 1].map((value) => (
            <g key={value}>
              <line
                x1="58"
                x2={width - 20}
                y1={y(String(value))}
                y2={y(String(value))}
                stroke="var(--line)"
                strokeDasharray="3 6"
              />
              <text
                x="8"
                y={y(String(value)) + 4}
                fill="var(--muted)"
                fontSize="12"
              >
                {value * 100}%
              </text>
            </g>
          ))}
          <path
            d={path}
            fill="none"
            stroke={primaryColour}
            strokeWidth="2"
            vectorEffect="non-scaling-stroke"
          />
          {nativeMode && (
            <>
              <path
                d={overlayPath}
                fill="none"
                stroke={primaryColour}
                strokeWidth="2"
                strokeDasharray="4 4"
              />
              {observed.at(-1)?.midpoint && (
                <circle
                  cx={x(observed.at(-1)!.time)}
                  cy={y(observed.at(-1)!.midpoint!)}
                  r="4"
                  fill={primaryColour}
                />
              )}
            </>
          )}
          <path
            d={comparisonPath}
            fill="none"
            stroke={comparisonColour}
            strokeWidth="2"
          />
          <g aria-hidden="true">
            {eligible.map((p) => (
              <circle
                key={p.time}
                cx={x(p.time)}
                cy={y(p.value!)}
                r="1.8"
                fill={primaryColour}
              />
            ))}
          </g>
          {selected?.value && (
            <g>
              <line
                x1={x(selected.time)}
                x2={x(selected.time)}
                y1="30"
                y2="245"
                stroke="var(--muted)"
                strokeDasharray="3 4"
              />
              <circle
                cx={x(selected.time)}
                cy={y(selected.value)}
                r="4"
                fill={primaryColour}
              />
            </g>
          )}
          <text x="58" y="279" fill="var(--muted)" fontSize="12">
            {duration >= 86400000
              ? new Date(start).toLocaleDateString("en-GB", {
                  day: "2-digit",
                  month: "short",
                  timeZone: "UTC",
                })
              : new Date(start).toLocaleTimeString("en-GB", {
                  hour: "2-digit",
                  minute: "2-digit",
                  timeZone: "UTC",
                })}
          </text>
          <text x={width - 55} y="279" fill="var(--muted)" fontSize="12">
            Now UTC
          </text>
        </svg>
        {!eligible.length && (
          <div className="chart-empty">
            {history.isLoading
              ? "Loading available history…"
              : history.isError
                ? "History temporarily unavailable"
                : "No probability history yet"}
            <small>
              {nativeMode
                ? "No native trade candles returned for this window."
                : "Fresh two-sided quotes appear here as they are observed. One-sided books do not supply a midpoint."}
            </small>
          </div>
        )}
      </div>
      {nativeMode && (
        <p className="small-note">
          Native OHLC bars are executed-trade prices; live quote midpoints are
          separate. Reported window volume:{" "}
          {history.data?.native?.candles.length
            ? history.data.native.candles.reduce(
                (total, c) => decimalAdd(total, c.volume),
                "0",
              )
            : "Unavailable"}{" "}
          shares.
        </p>
      )}
      {eligible.length > 0 && (
        <input
          aria-label="Chart observation"
          className="chart-scrubber"
          type="range"
          min="0"
          max={eligible.length - 1}
          value={cursor ?? eligible.length - 1}
          onChange={(e) => setCursor(Number(e.target.value))}
        />
      )}
      <div className="chart-footnote">
        <span>
          {history.data?.recordingError ||
            (range === "all"
              ? "Partial coverage · all retained history (30-day cap)"
              : undefined) ||
            (nativeMode
              ? "Partial native history · candle opening timestamps"
              : "Partial coverage · quote-derived, not executed trades")}
        </span>
        <span>
          {nativeMode ? chartPoints.length : points.length} observations · gaps
          are left open · quote feed: {state}
        </span>
      </div>
    </section>
  );
}
