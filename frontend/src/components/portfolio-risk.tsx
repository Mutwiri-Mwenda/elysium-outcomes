"use client";
import { useCallback, useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { AccountDashboard, useAccountProfile } from "./account-dashboard";
import { Provenance } from "./shell";
import {
  read,
  balanceSchema,
  bookSchema,
  settlementSchema,
  displayMarketTitle,
  displaySide,
  type Market,
} from "@/lib/api";
import {
  decimalCompare as cmp,
  percentOf,
  decimalSubtract as sub,
  decimalProduct as mul,
} from "@/lib/terminal-math";
import {
  activitySchema,
  accountPerformance,
  historyImport,
  available,
  fresh,
  groups,
  scenario,
  sum,
  valid,
  valuePosition,
  verifiedPnL,
  type Holding,
  type EventRow,
} from "@/lib/portfolio";

type Props = {
  owner: string;
  network: string;
  holdings: Holding[];
  markets: Market[];
  observedAt: string | null;
  fixture: boolean;
  refresh: () => void;
  busy: boolean;
};
const missing = "Unavailable";
const colors = [
  "#d5f6a0",
  "#85c7bc",
  "#f4c594",
  "#b8b3ef",
  "#e39ea6",
  "#92bce5",
];
const stamp = (time: string) => new Date(Number(time)).toLocaleString();
const amount = (n?: string) => (n === undefined ? "—" : n);
const money = (n?: string) => (n === undefined ? missing : n + " USDC");
const sideName = (b: Holding, m?: Market) =>
  m ? displaySide(m, m.sides[Number(b.side)]) : "Side " + b.side;
const label = (b: Holding, m?: Market) =>
  "#" + b.outcome + " · " + sideName(b, m);

async function observe(
  owner: string,
  network: string,
  b: Holding,
  signal: AbortSignal,
) {
  const path = b.outcome + "/book/" + b.side;
  const book = await read(
    "/api/markets/" + path + "?network=" + network,
    bookSchema,
    signal,
  );
  if (
    !book.data ||
    !book.provenance ||
    book.mode !== "upstream" ||
    book.provenance.sourceTimestamp !== book.data.time ||
    book.data.coin !== "#" + b.coin.slice(1)
  )
    return;
  let balance = b;
  let balanceTime: string | null = null;
  if (book.provenance.provider === "elysium") {
    const check = await read(
      `/api/balances/${owner}/${b.outcome}/${b.side}?network=${network}`,
      z.array(balanceSchema),
      signal,
    );
    const row = check.data[0];
    if (
      check.provenance?.provider !== "elysium" ||
      check.provenance.snapshot?.epoch !== book.provenance.snapshot?.epoch ||
      check.data.length !== 1 ||
      row.coin !== b.coin ||
      row.outcome !== b.outcome ||
      row.side !== b.side ||
      cmp(row.total, b.total) !== 0 ||
      cmp(row.hold, b.hold) !== 0 ||
      cmp(row.entryNotional, b.entryNotional) !== 0
    )
      return;
    balance = row;
    balanceTime = check.provenance.sourceTimestamp;
  } else if (book.provenance.provider !== "hyperliquid") return;
  const valuation = valuePosition(balance, book.data);
  if (!valuation) return;
  return {
    ...valuation,
    provider: book.provenance.provider,
    pin: book.provenance.snapshot?.coreHeight,
    reason: book.provenance.fallbackReason,
    observedAt: book.observedAt,
    time: book.data.time,
    balanceTime,
  };
}
type Observation = Awaited<ReturnType<typeof observe>>;
async function observeAll(
  owner: string,
  network: string,
  items: Holding[],
  signal: AbortSignal,
) {
  const results = new Map<string, Observation>();
  const pending = items.slice(0, 24);
  async function worker() {
    while (pending.length && !signal.aborted) {
      const b = pending.shift()!;
      try {
        results.set(b.coin, await observe(owner, network, b, signal));
      } catch {
        results.set(b.coin, undefined);
      }
    }
  }
  await Promise.all([worker(), worker(), worker()]);
  return results;
}
function useActivity(
  owner: string,
  network: string,
  kind: "fills" | "orders" | "history",
  enabled: boolean,
) {
  return useQuery({
    queryKey: ["portfolio-activity", network, owner, kind],
    enabled,
    retry: false,
    gcTime: 0,
    staleTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    queryFn: async ({ signal }) => {
      const history = historyImport();
      let cursor = "";
      const times: string[] = [];
      for (let page = 0; page < 10; page++) {
        const r = await read(
          "/api/balances/" +
            owner +
            "/" +
            kind +
            "?network=" +
            network +
            cursor,
          activitySchema,
          signal,
        );
        if (
          r.mode !== "upstream" ||
          r.data.owner !== owner ||
          r.data.kind !== kind ||
          r.provenance?.provider !== "hyperliquid" ||
          r.provenance.kind !== "http_observation" ||
          !r.observedAt
        )
          throw Error("Activity mismatch");
        times.push(r.observedAt);
        if (kind !== "history") return { ...r, times };
        cursor = history.append(r.data);
        if (!cursor)
          return {
            ...r,
            times,
            observedAt: times[0],
            data: { ...r.data, rows: history.rows, sourceCount: history.count },
          };
      }
      throw Error("History page budget exceeded");
    },
  });
}
function Activity({ rows, fills }: { rows: EventRow[]; fills: boolean }) {
  const [page, setPage] = useState(0);
  const ordered = [...rows].sort((a, b) => cmp(b.time, a.time));
  const index = Math.min(page, Math.max(0, Math.ceil(rows.length / 10) - 1));
  if (!rows.length) return <p>No matching outcomes in this response.</p>;
  return (
    <>
      <div
        className="table-scroll"
        tabIndex={0}
        role="region"
        aria-label={fills ? "Recent fills" : "Resting orders"}
      >
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Outcome coin</th>
              <th>Direction</th>
              <th>{fills ? "Filled" : "Remaining"}</th>
              <th>Price</th>
              {fills && (
                <>
                  <th>Fee</th>
                  <th>Liquidity</th>
                  <th>Builder component</th>
                </>
              )}
              <th>Order ID</th>
              {fills && <th>Trade ID</th>}
            </tr>
          </thead>
          <tbody>
            {ordered.slice(10 * index, 10 * index + 10).map((x, i) => (
              <tr key={i}>
                <td>{stamp(x.time)}</td>
                <td>{x.coin}</td>
                <td>{x.side === "B" ? "Buy" : "Sell"}</td>
                <td>{x.quantity}</td>
                <td>{x.price}</td>
                {fills && (
                  <td>
                    {x.fee} {x.feeToken}
                  </td>
                )}
                {fills && (
                  <>
                    <td>
                      {x.crossed === undefined
                        ? "Unknown"
                        : x.crossed
                          ? "Taker"
                          : x.fee && cmp(x.fee, "0") < 0
                            ? "Maker rebate"
                            : "Maker"}
                    </td>
                    <td>
                      {x.builderFee === undefined
                        ? "Unreported"
                        : x.builderFee + " " + x.feeToken}
                    </td>
                  </>
                )}
                <td>{x.orderId}</td>
                {fills && <td>{x.tradeId}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {rows.length > 10 && (
        <div className="risk-actions">
          <button disabled={!index} onClick={() => setPage(index - 1)}>
            Previous
          </button>
          Page {index + 1} of {Math.ceil(rows.length / 10)}
          <button
            disabled={(index + 1) * 10 >= rows.length}
            onClick={() => setPage(index + 1)}
          >
            Next
          </button>
        </div>
      )}
    </>
  );
}

function Allocation({ entries, unit }: { entries: string[][]; unit: string }) {
  const [focus, setFocus] = useState("");
  const total = sum(entries.map((x) => x[1]));
  if (cmp(total, "0") <= 0) return <p>Allocation requires a positive total.</p>;
  const shown =
    entries.length > 6
      ? [
          ...entries.slice(0, 5),
          ["Remaining groups", sum(entries.slice(5).map((x) => x[1]))],
        ]
      : entries;
  const selected = shown.find(([key]) => key === focus) ?? shown[0];
  let offset = 0;
  return (
    <div className="risk-allocation">
      <div className="risk-ring">
        <svg viewBox="0 0 120 120" aria-hidden="true">
          {shown.map(([key, v], i) => {
            const width = Number(percentOf(v, total)),
              start = offset;
            offset += width;
            return (
              <circle
                key={key}
                cx="60"
                cy="60"
                r="51"
                fill="none"
                stroke={colors[i]}
                strokeWidth={selected[0] === key ? 12 : 7}
                pathLength="100"
                strokeDasharray={width + " " + (100 - width)}
                strokeDashoffset={-start}
                transform="rotate(-90 60 60)"
              />
            );
          })}
        </svg>
        <div aria-live="polite">
          <strong>{percentOf(selected[1], total)}%</strong>
          <small>{selected[0]}</small>
        </div>
      </div>
      <div className="risk-legend">
        {shown.map(([key, v], i) => (
          <button
            key={key}
            aria-pressed={selected[0] === key}
            onClick={() => setFocus(key)}
          >
            <i style={{ background: colors[i] }} />
            {key}
            <span>
              {v} {unit}
            </span>
          </button>
        ))}
      </div>
    </div>
  );
}

function Scenario({
  items,
  markets,
  network,
  fixture,
  observedAt,
  now,
  onSettled,
}: {
  onSettled: (id: string) => void;
  observedAt: string | null;
  now: number;
  items: Holding[];
  markets: Market[];
  network: string;
  fixture: boolean;
}) {
  const [coin, setCoin] = useState("");
  const [fraction, setFraction] = useState("100");
  const selected = items.find((b) => b.coin === coin) ?? items[0];
  const market = markets.find((m) => m.id === selected.outcome);
  const check = useQuery({
    queryKey: ["payout", network, selected.outcome, observedAt],
    retry: false,
    enabled: !fixture,
    staleTime: 0,
    queryFn: ({ signal }) =>
      read(
        `/api/markets/${selected.outcome}/settlement?network=${network}`,
        settlementSchema,
        signal,
      ),
  });
  const report = check.data?.data;
  const unknown =
    check.data?.provenance?.outcomeStatus === 3 ||
    (report && report.fraction === undefined);
  const settled = !!report || market?.status === "reported-settled";
  useEffect(() => {
    if (
      selected.outcome &&
      (unknown || (report && report.id === selected.outcome))
    )
      onSettled(selected.outcome);
  }, [report, unknown, selected.outcome, onSettled]);
  const payout = (f: string) =>
    scenario(
      selected.side === "0" ? selected.total : "0",
      selected.side === "1" ? selected.total : "0",
      f,
    );
  const value = mul(fraction, "0.01");
  const quote = market?.quote;
  const reported =
    report?.fraction !== undefined &&
    report.id === selected.outcome &&
    valid(report.fraction) &&
    valid(report.complement) &&
    cmp(sum([report.fraction, report.complement]), "1") === 0 &&
    fresh(observedAt, now) &&
    fresh(check.data?.observedAt, now) &&
    !check.isError &&
    check.data?.mode === "upstream"
      ? payout(report.fraction)
      : undefined;
  return (
    <section className="risk-panel">
      <h2>Settlement scenarios</h2>
      <select
        aria-label="Scenario holding"
        value={selected.coin}
        onChange={(e) => setCoin(e.target.value)}
      >
        {items.map((x) => (
          <option key={x.coin} value={x.coin}>
            {label(
              x,
              markets.find((m) => m.id === x.outcome),
            )}{" "}
            · {x.total} shares
          </option>
        ))}
      </select>
      {!fixture && check.isPending ? (
        <p>Checking settlement…</p>
      ) : unknown || (settled && !report) ? (
        <p>Settled · payout unavailable</p>
      ) : report ? (
        <p>
          Reported gross payout on this quantity ·{" "}
          {reported !== undefined && quote ? reported + " " + quote : missing}
        </p>
      ) : (
        <>
          <div className="risk-scenario">
            <span>Hypothetical gross payout</span>
            <strong>{quote ? payout(value) + " " + quote : missing}</strong>
          </div>
          <svg
            className="risk-line"
            viewBox="0 0 300 68"
            preserveAspectRatio="none"
            aria-hidden="true"
          >
            {[6, 34, 62].map((y) => (
              <path key={y} d={`M4 ${y}H296`} stroke="var(--line)" />
            ))}
            <path
              d={selected.side === "0" ? "M4 62L296 6" : "M4 6L296 62"}
              fill="none"
              stroke="var(--accent)"
              strokeWidth="2"
            />
            <circle
              cx={4 + Number(fraction) * 2.92}
              cy={
                selected.side === "0"
                  ? 62 - Number(fraction) * 0.56
                  : 6 + Number(fraction) * 0.56
              }
              fill="var(--accent)"
              r="4"
            />
          </svg>
          <label>
            Side 0 settlement fraction · {fraction}%
            <input
              type="range"
              min="0"
              max="100"
              step="1"
              value={fraction}
              onChange={(e) => setFraction(e.target.value)}
            />
          </label>
          <div className="risk-between">
            <span>0% · {payout("0")}</span>
            <span>100% · {payout("1")}</span>
          </div>
          <p>
            One holding, before fees. This scenario assumes a fraction, without
            predicting resolution.
          </p>
        </>
      )}
      {check.data && <Provenance {...check.data} />}
      {check.isError && <p>Settlement report unavailable.</p>}
    </section>
  );
}

export function PortfolioRisk({
  owner,
  network,
  holdings,
  markets,
  observedAt,
  fixture,
  refresh,
  busy,
}: Props) {
  const queryClient = useQueryClient();
  const [settled, setSettled] = useState(new Set<string>());
  const onSettled = useCallback((id: string) => {
    setSettled((previous) =>
      previous.has(id) ? previous : new Set(previous).add(id),
    );
  }, []);
  const [mode, setMode] = useState("Market");
  const [metric, setMetric] = useState("Shares");
  const [activity, setActivity] = useState<
    "orders" | "fills" | "history" | null
  >(null);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const profile = useAccountProfile({ owner, network, now }, fixture);
  const positions = holdings.filter(
    (b) =>
      b.outcome !== undefined &&
      (b.side === "0" || b.side === "1") &&
      b.coin === "+" + b.outcome + b.side &&
      valid(b.total),
  );
  const items = positions.filter((b) => cmp(b.total, "0") > 0);
  const usdc = holdings.find((b) => b.coin === "USDC" && b.token === "0");
  const orders = useActivity(
    owner,
    network,
    "orders",
    !fixture && activity === "orders",
  );
  const fills = useActivity(
    owner,
    network,
    "fills",
    !fixture && activity === "fills",
  );
  const history = useActivity(
    owner,
    network,
    "history",
    !fixture && activity === "history",
  );
  const log =
    activity === "history" ? history : activity === "fills" ? fills : orders;
  const basis = activity === "history" ? history : fills;
  const events =
    !basis.isFetching &&
    !basis.isError &&
    basis.data?.times.every((at) => fresh(at, now)) &&
    !basis.data?.data.limited
      ? basis.data?.data.rows
      : undefined;
  const status = (q: typeof orders) =>
    q.isFetching
      ? "syncing"
      : q.isError
        ? "unavailable"
        : !q.data
          ? "not loaded"
          : fresh(q.data.observedAt, now)
            ? "current"
            : "stale";
  const books = useQuery({
    queryKey: ["portfolio-prices", network, owner, observedAt],
    enabled: !fixture && items.length > 0,
    gcTime: 0,
    retry: false,
    queryFn: ({ signal }) => observeAll(owner, network, items, signal),
  });
  const current = fresh(observedAt, now);
  const rows = positions
    .map((b) => {
      const m = markets.find((m) => m.id === b.outcome);
      const obs = books.data?.get(b.coin);
      const v =
        current &&
        m?.quote === "USDC" &&
        m.status !== "reported-settled" &&
        !settled.has(m.id) &&
        obs &&
        fresh(obs.observedAt, now) &&
        fresh(stampISO(obs.time), now) &&
        (!obs.balanceTime || fresh(stampISO(obs.balanceTime), now))
          ? obs
          : undefined;
      const pnl =
        current && m?.quote === "USDC" && events
          ? verifiedPnL(b, events, v?.mark)
          : undefined;
      return { b, m, v, pnl, obs };
    })
    .filter(
      ({ b, pnl }) => cmp(b.total, "0") > 0 || pnl?.realized !== undefined,
    );
  const performance =
    events &&
    profile.supported &&
    profile.current &&
    !profile.query.isFetching &&
    !busy &&
    !books.isError &&
    !books.isFetching
      ? accountPerformance(holdings, rows, events)
      : undefined;
  const marked = rows.filter((r) => r.v?.mark !== undefined);
  const total = marked.length ? sum(marked.map((x) => x.v!.mark!)) : undefined;
  const priced = metric === "Value" && !!total && cmp(total, "0") > 0;
  const exposure = groups(
    (priced ? marked : rows.filter(({ b }) => cmp(b.total, "0") > 0)).map(
      ({ b, m, v }) => ({
        key: mode === "Market" ? "#" + b.outcome : m?.category || "Unknown",
        amount: priced ? v!.mark! : b.total,
      }),
    ),
  );
  const base = sum(exposure.map((x) => x[1]));
  const largest = exposure[0];
  const cash = usdc && available(usdc);
  const capital =
    total && marked.length === items.length && usdc && cash !== undefined
      ? sum([total, usdc.total])
      : undefined;
  return (
    <section className="risk" aria-label="Portfolio intelligence">
      <div className="risk-between">
        <div>
          <h2>Portfolio overview</h2>
          <p>
            {fixture
              ? "Historical capture"
              : current
                ? "Account snapshot"
                : "Stale account · refresh to value"}{" "}
            · {network} · {owner.slice(0, 8)}…{owner.slice(-6)}
          </p>
        </div>
        <button
          className="button secondary"
          disabled={busy || books.isFetching}
          onClick={() => {
            refresh();
            if (!fixture)
              queryClient.refetchQueries({
                queryKey: ["account", network, owner, "profile"],
                exact: true,
              });
            if (activity) log.refetch();
          }}
        >
          Refresh
        </button>
      </div>
      <AccountDashboard
        profileState={profile}
        scope={{ owner, network, now }}
        fixture={fixture}
        balances={
          fixture
            ? "captured"
            : busy
              ? "syncing"
              : current
                ? "current"
                : "stale"
        }
        orders={status(orders)}
        fills={status(basis)}
      />
      <div className="risk-metrics">
        <div>
          Unheld USDC<strong>{amount(cash)}</strong>
          <small>{usdc ? usdc.hold + " on hold" : "No USDC row"}</small>
        </div>
        <div>
          Outcome midpoint · USDC<strong>{amount(total)}</strong>
          <small>
            {books.isFetching
              ? "Checking books"
              : marked.length + " of " + items.length + " positions priced"}
          </small>
        </div>
        <div>
          Markets<strong>{new Set(items.map((x) => x.outcome)).size}</strong>
          <small>{items.length} outcome positions</small>
        </div>
        <div>
          Largest {mode.toLowerCase()}
          <strong>
            {largest && cmp(base, "0") > 0
              ? percentOf(largest[1], base) + "%"
              : "—"}
          </strong>
          <small>
            {largest?.[0]} · {priced ? "marked value" : "share count"}
          </small>
        </div>
      </div>
      {capital && total && cmp(capital, "0") > 0 && (
        <p>
          USDC plus marked outcomes · {money(capital)} ·{" "}
          {percentOf(total, capital)}% allocated to outcomes. Other spot assets
          excluded.
        </p>
      )}
      {items.length > 0 && (
        <>
          <div className="risk-grid">
            <section className="risk-panel">
              <h2>Exposure</h2>
              <div className="risk-actions">
                {["Market", "Category"].map((x) => (
                  <button
                    key={x}
                    aria-pressed={mode === x}
                    onClick={() => setMode(x)}
                  >
                    {x}
                  </button>
                ))}
                <select
                  aria-label="Exposure measure"
                  value={priced ? "Value" : "Shares"}
                  onChange={(e) => setMetric(e.target.value)}
                >
                  <option>Shares</option>
                  <option disabled={!total || cmp(total, "0") === 0}>
                    Value
                  </option>
                </select>
              </div>
              <Allocation
                entries={exposure}
                unit={priced ? "USDC" : "shares"}
              />
              <p>
                {priced
                  ? "Weights cover priced holdings only."
                  : "Share count measures quantity. Switch to value for priced exposure."}
              </p>
            </section>
            <Scenario
              items={items}
              markets={markets}
              network={network}
              fixture={fixture}
              observedAt={observedAt}
              now={now}
              onSettled={onSettled}
            />
          </div>
        </>
      )}
      {rows.length > 0 && (
        <>
          <h2>Valuation and exit risk</h2>
          <p>
            Midpoint marks use total shares. Sell estimates walk displayed bids
            for unheld shares only, before fees. Depth may change or overlap
            across sides.
          </p>
          <div
            className="table-scroll"
            tabIndex={0}
            role="region"
            aria-label="Position risk"
          >
            <table>
              <thead>
                <tr>
                  {[
                    "Holding",
                    "Midpoint value",
                    "Bid proceeds",
                    "Unsold shares",
                    "Realized P&L",
                    "Unrealized P&L",
                    "Price source",
                  ].map((x) => (
                    <th key={x}>{x}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.map(({ b, m, v, pnl, obs }) => (
                  <tr key={b.coin}>
                    <td>
                      {label(b, m)}
                      <small>
                        {m ? displayMarketTitle(m) : "Metadata unavailable"}
                      </small>
                    </td>
                    <td>{amount(v?.mark)}</td>
                    <td>{amount(v?.exit?.notional)}</td>
                    <td>
                      {available(b) === "0" ? (
                        cmp(b.total, "0") === 0 ? (
                          "Closed"
                        ) : (
                          "All held"
                        )
                      ) : v?.exit?.partial ? (
                        <strong>{v.exit.unfilled} · partial</strong>
                      ) : (
                        amount(v?.exit?.unfilled)
                      )}
                    </td>
                    <td>{amount(pnl?.realized)}</td>
                    <td>{amount(pnl?.unrealized)}</td>
                    <td>
                      {obs ? (
                        <>
                          {obs.provider === "elysium"
                            ? "Elysium · pin " + obs.pin
                            : "Hyperliquid"}
                          <small>
                            {stamp(obs.time)}
                            {!v ? " · excluded" : ""}
                            {obs.reason && " · " + obs.reason}
                          </small>
                        </>
                      ) : (
                        missing
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p>
            Amounts in USDC. Dashes mark unavailable values. Prices are separate
            observations within 30 seconds. Elysium pins are sequencer-attested.{" "}
            {items.length > 24 && "Book checks cover the first 24 positions."}
          </p>
        </>
      )}
      <h2>Account-wide HIP-4 performance</h2>
      {performance ? (
        <p>
          Net {performance.net} USDC · Realized {performance.realized} ·
          Unrealized {performance.unrealized} ·{" "}
          {activity === "history" ? "Imported" : "Recent"} fills only
        </p>
      ) : (
        <p>
          Requires a current native account and all outcome balances and fills
          reconciled with fresh USDC marks.
        </p>
      )}
      <h2>Orders and execution history</h2>
      <p>
        {fixture
          ? "Orders and fills were not captured."
          : "Direct Hyperliquid account reads. Load fills to check cost basis. Refresh to update the snapshot."}{" "}
        P&amp;L covers reconciled fills in this window, net of reported USDC
        fees. Reported builder components are included in fees.
      </p>
      <div className="risk-actions">
        {(["orders", "fills", "history"] as const).map((k) => (
          <button
            key={k}
            disabled={fixture}
            aria-pressed={activity === k}
            onClick={() => setActivity(k)}
          >
            {k === "orders"
              ? "Open orders"
              : k === "history"
                ? "Import history"
                : "Recent fills"}
          </button>
        ))}
      </div>
      {activity === "history" && (
        <p>
          Up to 10,000 recent fills across all assets · 2,000 per request. This
          may take a minute. Earlier activity may be missing.
        </p>
      )}
      {activity &&
        (log.isFetching ? (
          <p role="status">Reading activity…</p>
        ) : log.error ? (
          <p role="alert">Activity unavailable.</p>
        ) : (
          log.data && (
            <>
              <Provenance {...log.data} />
              <p>
                {!fresh(log.data.observedAt, now) && "Stale snapshot · "}
                {activity === "fills"
                  ? "Recent window of up to 2,000 fills across all assets. Earlier executions may be absent."
                  : activity === "history"
                    ? log.data.data.sourceCount +
                      " source fills · " +
                      log.data.times.length +
                      " page(s) · " +
                      log.data.times[0] +
                      " to " +
                      log.data.times.at(-1) +
                      (log.data.data.limited ? " · Import limit reached" : "")
                    : "Reported resting orders at retrieval."}{" "}
                Showing outcomes only.
              </p>
              <Activity
                key={activity}
                rows={log.data.data.rows}
                fills={activity !== "orders"}
              />
            </>
          )
        ))}
    </section>
  );
}
function stampISO(time: string) {
  const t = new Date(Number(time));
  return Number.isFinite(t.getTime()) ? t.toISOString() : undefined;
}
