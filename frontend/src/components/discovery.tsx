"use client";
import { outcomeIdentity, seriesColour } from "@/lib/semantics";
import { ArrowRight, Flame, Search } from "lucide-react";
import {
  MarketIcon,
  MarketPreview,
  marketDeadline,
  marketQuestion,
} from "./market-preview";
import { useActivity } from "./executions";
import { Watchlist } from "./watchlist";
import { compact } from "@/lib/pulse";
import { Underlyings } from "./underlyings";
import { Movement } from "./movement";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { z } from "zod";
import { useNetwork, Loading, ErrorState, Provenance } from "./shell";
import { marketSchema, read, displaySide, type Market } from "@/lib/api";
import {
  getIntelligence,
  discoverySide,
  marketName,
  marketLink,
  numberText,
  probabilityText,
  metric,
  rowUsable,
  filterMarkets,
  sortMarkets,
  groupMarkets,
  observedStatus,
  age,
  labels,
  movementPP,
  freshnessOfSignal,
  type Row,
  type Signal,
  type Intel,
} from "@/lib/intelligence";
import {
  estimateFill,
  quantityFromQuote,
  midpointWarning,
  decimalCompare,
  decimalSubtract,
  type Book,
} from "@/lib/terminal-math";

export function useIntelligence() {
  const { network } = useNetwork();
  return useQuery({
    queryKey: ["intelligence", network],
    queryFn: ({ signal }) => getIntelligence(network, signal),
    staleTime: 4000,
    refetchInterval: 5000,
    retry: 1,
  });
}
function useNow() {
  const [now, set] = useState(0);
  useEffect(() => {
    set(Date.now());
    const t = setInterval(() => set(Date.now()), 2000);
    return () => clearInterval(t);
  }, []);
  return now;
}
const visibleMetric = (r: Row | undefined, k: string) =>
  r?.state === "historical fixture" ? r.latest?.metrics[k] : metric(r, k);
function quoteWarning(row?: Row) {
  return row?.latest?.book && visibleMetric(row, "midpoint")
    ? midpointWarning(
        row.latest.book,
        row.state === "fresh" && row.market.status !== "reported-settled",
      )
    : undefined;
}
export function DiscoveryNav({
  active,
  network,
}: {
  active: string;
  network: string;
}) {
  return (
    <nav className="discovery-nav" aria-label="Markets sections">
      {["overview", "cards", "table", "catalysts", "activity", "signals"].map(
        (v) => (
          <Link
            key={v}
            className={active === v ? "selected" : ""}
            href={`/markets?view=${v}&network=${network}`}
          >
            {v[0].toUpperCase() + v.slice(1)}
          </Link>
        ),
      )}
      <Link
        className="ask-entry"
        href={`/markets?view=signals&network=${network}#research-desk`}
      >
        ✧ Ask Kataret ↗
      </Link>
    </nav>
  );
}
function Coverage({ data, error }: { data?: Intel; error?: boolean }) {
  return (
    <div className="coverage-line">
      <span className="dot" />
      {data?.sourceKind === "controlled_test" && (
        <strong>Controlled test scenario · </strong>
      )}
      {data
        ? `${data.fresh} fresh / ${data.observed} observed · ${data.catalogueCount} catalogue definitions`
        : "Scanner observations unavailable"}
      <span>{data?.scope || "Catalogue browsing remains available"}</span>
      {error && <span>Retrying observations</span>}
      {data?.persistenceError && <strong>{data.persistenceError}</strong>}
      {data?.historyError && <strong>{data.historyError}</strong>}
      {data && (
        <details className="scanner-coverage">
          <summary>Scanner coverage & limits</summary>
          <p>
            {data.concurrentPerNetwork} rotating shared subscriptions from at
            most {data.maxTrackedPerNetwork} selected side-zero markets per
            network; sample every {data.sampleSeconds}s, rotate every{" "}
            {data.rotationSeconds}s. Catalogue selection is fixed for this
            process lifetime; restart refreshes the universe. Interactive
            subscriptions retain the shared stream capacity.
          </p>
          <p>
            Selected IDs: {(data.selected || []).join(", ") || "Unavailable"} ·
            currently unobserved/stale:{" "}
            {(data.selected || [])
              .filter(
                (id) =>
                  !data.rows.some((r) => r.market.id === id && rowUsable(r)),
              )
              .join(", ") || "None"}
          </p>
          <p>
            Last scan:{" "}
            {data.lastScan.startsWith("0001")
              ? "Not observed"
              : new Date(data.lastScan).toUTCString()}{" "}
            · {data.historyPoints} scanner points per market; durable quote
            history has separate documented limits.
          </p>
        </details>
      )}
    </div>
  );
}
function Spark({ row, field = "midpoint" }: { row?: Row; field?: string }) {
  const values = (row?.history || [])
    .map((p) => ({ time: Number(p.time), v: p.metrics[field] }))
    .filter((p) => p.v !== undefined);
  if (values.length < 2)
    return <div className="spark-empty">History not yet sufficient</div>;
  const first = values[0].time,
    last = values.at(-1)!.time;
  const nums = values.map((p) => Number(p.v));
  const lo = field === "midpoint" ? 0 : Math.min(...nums),
    hi = field === "midpoint" ? 1 : Math.max(...nums);
  let d = "";
  values.forEach((p, i) => {
    const gap = i > 0 && p.time - values[i - 1].time > 30000;
    d += `${i === 0 || gap ? "M" : "L"}${4 + ((p.time - first) / Math.max(1, last - first)) * 292},${76 - ((Number(p.v) - lo) / Math.max(0.000001, hi - lo)) * 70} `;
  });
  return (
    <svg
      viewBox="0 0 300 82"
      role="img"
      aria-label={`Actual recorded ${field} observations`}
      className="discovery-spark"
    >
      <path
        d={d}
        fill="none"
        stroke={
          field === "midpoint"
            ? seriesColour(row?.market.sides[0] || "", row?.market.id || "")
            : field === "bidDepth"
              ? "var(--book-bid)"
              : "#60A5FA"
        }
        strokeWidth="2"
      />
    </svg>
  );
}
function Outcome({
  m,
  side,
  row,
  network,
}: {
  m: Market;
  side: number;
  row?: Row;
  network: string;
}) {
  const value = side === 0 ? visibleMetric(row, "midpoint") : undefined;
  return (
    <Link
      className="outcome-chip"
      data-outcome={outcomeIdentity(discoverySide(m, side))}
      href={marketLink(m, network, side)}
    >
      <span>{discoverySide(m, side)}</span>
      <b data-availability={value === undefined ? "unavailable" : "available"}>
        {value === undefined ? "Unavailable" : probabilityText(value)}
      </b>
      <span aria-hidden="true">↗</span>
    </Link>
  );
}
function MarketCard({
  m,
  row,
  network,
  feature,
  selected,
  volume,
}: {
  m: Market;
  row?: Row;
  network: string;
  feature?: () => void;
  selected?: boolean;
  volume?: string;
}) {
  const p = visibleMetric(row, "midpoint");
  const warning = quoteWarning(row);
  return (
    <article
      className="discovery-card binary-card"
      data-featured={selected || undefined}
    >
      <div className="card-top">
        <MarketIcon category={m.category} symbol={m.underlying?.symbol} />
        <span>{m.category}</span>
        <span className="card-status">
          {row?.state === "historical fixture"
            ? "Historical"
            : observedStatus(m, row).replaceAll("-", " ")}
        </span>
      </div>
      <Link
        className="market-row discovery-market-link"
        href={marketLink(m, network)}
      >
        <h2>{marketQuestion(m)}</h2>
        <span className="sr-only">#{m.id}</span>
      </Link>
      <div className="market-card-price">
        <div
          className="binary-price"
          data-outcome={outcomeIdentity(discoverySide(m, 0))}
        >
          <strong
            data-availability={p === undefined ? "unavailable" : "available"}
          >
            {probabilityText(p)}
          </strong>
          <span>
            {discoverySide(m, 0)} ·{" "}
            {warning ? "Unreliable midpoint" : "indicative midpoint"}
          </span>
        </div>
        {row && <Spark row={row} />}
      </div>
      <div className="card-outcomes">
        {m.sides.map((_, side) => (
          <Outcome key={side} m={m} side={side} row={row} network={network} />
        ))}
      </div>
      <div className="card-financials">
        <span>
          Bid depth{" "}
          <b>
            {numberText(visibleMetric(row, "bidNotional"), 2)} {m.quote || ""}
          </b>
        </span>
        <span>
          Spread <b>{numberText(visibleMetric(row, "spreadBps"), 2)} bps</b>
        </span>
        <span>
          Move{" "}
          <b>
            <Movement
              value={rowUsable(row) ? row?.movement : undefined}
              text={numberText(row?.movement, 2)}
              suffix=" pp"
            />
          </b>
        </span>
      </div>
      <div className="card-bottom">
        <span title="Resolution deadline or scheduled expiry">
          {marketDeadline(m)}
        </span>
        {feature && (
          <span title="Side 0 volume over 24 hours">
            {volume ?? "Volume unavailable"}
          </span>
        )}
        {feature && (
          <button className="text-link" onClick={feature}>
            Preview <ArrowRight size={13} />
          </button>
        )}
      </div>
    </article>
  );
}
function GroupCard({
  group,
  rows,
  network,
}: {
  group: ReturnType<typeof groupMarkets>["groups"][number];
  rows: Row[];
  network: string;
}) {
  const [expanded, set] = useState(false);
  return (
    <article className="discovery-card grouped-card">
      <div className="card-top">
        <span className="category-glyph">≋</span>
        <span>{group.markets.length} related outcomes</span>
      </div>
      <h2>
        {group.name.startsWith("template:")
          ? group.name.slice(9).replace(/([a-z])([A-Z])/g, "$1 $2")
          : group.name}
      </h2>
      <p className="micro">
        Metadata-linked outcomes · exclusivity is not assumed
      </p>
      <div className="group-outcomes">
        {group.markets.slice(0, expanded ? undefined : 4).map((m) => {
          const row = rows.find((r) => r.market.id === m.id),
            p = visibleMetric(row, "midpoint");
          return (
            <div key={m.id}>
              <Link
                className="market-row discovery-market-link"
                href={marketLink(m, network)}
              >
                <span>{marketName(m)}</span>
                <b
                  data-availability={
                    p === undefined ? "unavailable" : "available"
                  }
                  data-outcome={outcomeIdentity(discoverySide(m, 0))}
                >
                  {probabilityText(p)}
                </b>
                <span className="sr-only">#{m.id}</span>
              </Link>
              <div
                className="probability-track"
                data-outcome={outcomeIdentity(discoverySide(m, 0))}
              >
                <span
                  style={{
                    backgroundColor: seriesColour(discoverySide(m, 0), m.id),
                    width: p === undefined ? "0%" : Number(p) * 100 + "%",
                  }}
                />
              </div>
              {quoteWarning(row) && <small>Unreliable midpoint</small>}
              <div className="group-actions">
                {m.sides.map((_, side) => (
                  <Outcome
                    key={side}
                    m={m}
                    side={side}
                    row={row}
                    network={network}
                  />
                ))}
              </div>
            </div>
          );
        })}
      </div>
      <div className="card-bottom">
        <span>
          {
            group.markets.filter((m) =>
              rowUsable(rows.find((r) => r.market.id === m.id)),
            ).length
          }{" "}
          fresh observed ·{" "}
          {group.markets.filter((m) => m.status === "reported-settled").length}{" "}
          reported settled / {group.markets.length} linked definitions
        </span>
        <span>
          {group.markets.find((m) => m.catalyst)?.catalyst?.kind ||
            "Event time not verified"}
        </span>
      </div>
      {group.markets.length > 4 && (
        <button className="text-button" onClick={() => set(!expanded)}>
          {expanded ? "Show fewer" : `Show all ${group.markets.length}`} ↓
        </button>
      )}
    </article>
  );
}
export function Discovery() {
  const params = useSearchParams();
  const { network, setNetwork } = useNetwork();
  const view = params.get("view") || "overview";
  const [search, setSearch] = useState(""),
    [category, setCategory] = useState("All markets"),
    [status, setStatus] = useState("all"),
    [sort, setSort] = useState("name"),
    [grouped, setGrouped] = useState(false),
    [page, setPage] = useState(1);
  useEffect(() => {
    const n = params.get("network");
    if (n === "mainnet" || n === "testnet") setNetwork(n);
    if (params.get("category")) setCategory(params.get("category")!);
  }, [params, setNetwork]);
  useEffect(
    () => setPage(1),
    [search, category, status, sort, grouped, network, view],
  );
  const intel = useIntelligence();
  const query = useQuery({
    queryKey: ["markets", network],
    queryFn: ({ signal }) =>
      read(`/api/markets?network=${network}`, z.array(marketSchema), signal),
  });
  const rows = intel.data?.data.rows || [];
  const all = query.data?.data || [];
  const filtered = sortMarkets(
    filterMarkets(all, rows, search, category, status, grouped),
    rows,
    sort,
  );
  const perPage = view === "overview" ? 8 : 20;
  const pageMarkets = filtered.slice((page - 1) * perPage, page * perPage);
  const relation = groupMarkets(filtered);
  const cardItems = [
    ...relation.groups.map((group) => ({ group, market: group.markets[0] })),
    ...relation.singles.map((market) => ({ group: null, market })),
  ].sort((a, b) => filtered.indexOf(a.market) - filtered.indexOf(b.market));
  const visibleCards = cardItems.slice((page - 1) * 20, page * 20);
  const pageCount = view === "cards" ? cardItems.length : filtered.length;
  const categories = [
    "Crypto",
    "Sports",
    "Macro",
    "Technology",
    "Politics",
    "Other",
  ].filter((c) => c !== "Politics" || all.some((m) => m.category === c));
  const special = ["signals", "activity", "catalysts"].includes(view);
  const overview = view === "overview";
  const [selection, setSelection] = useState<{ network: string; id: string }>();
  const featuredCards = [...cardItems]
    .sort(
      (a, b) =>
        Number(rowUsable(rows.find((r) => r.market.id === b.market.id))) -
        Number(rowUsable(rows.find((r) => r.market.id === a.market.id))),
    )
    .slice(0, 4);
  const featured =
    (selection?.network === network &&
      filtered.find((m) => m.id === selection.id)) ||
    featuredCards.find((item) => item.market.underlying)?.market ||
    featuredCards[0]?.market;
  const featureActivity = useActivity(
    network,
    featured?.id ?? "",
    0,
    overview && !!featured && query.data?.mode === "upstream",
  );
  const observedVolume =
    featureActivity.data?.volumeAt &&
    Date.now() - Date.parse(featureActivity.data.volumeAt) < 120000
      ? featureActivity.data.dayNotional
      : undefined;
  const featureVolume =
    observedVolume === undefined
      ? undefined
      : compact(observedVolume) + " " + (featured?.quote ?? "quote units");
  useEffect(() => {
    const focusSearch = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        const input = document.getElementById("market-search");
        if (input) {
          event.preventDefault();
          input.focus();
        }
      }
    };
    window.addEventListener("keydown", focusSearch);
    return () => window.removeEventListener("keydown", focusSearch);
  }, []);
  useEffect(() => {
    if (window.location.hash === "#market-search")
      document.getElementById("market-search")?.focus();
  }, [view]);
  return (
    <div
      className={
        overview
          ? "workspace discovery markets-overview"
          : "workspace discovery"
      }
    >
      <div className="markets-hero">
        <div className="markets-intro">
          <h1>
            {view === "signals" ? (
              "Market intelligence"
            ) : (
              <>
                Trade what you <em>believe.</em>
              </>
            )}
          </h1>
          <p>
            {view === "signals"
              ? "Asset prices, market signals, catalysts and research."
              : "Prediction markets for crypto, macro, sports and more."}
          </p>
          {view !== "signals" && (
            <label className="markets-search">
              <Search size={19} aria-hidden />
              <input
                id="market-search"
                aria-label="Search markets"
                placeholder="Search markets, assets, or questions…"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
              <kbd aria-hidden>⌘ K</kbd>
            </label>
          )}
        </div>
        {overview && <Underlyings compact />}
      </div>
      {overview && <Watchlist markets={all} live={query.data?.mode === "upstream"} />}
      {!overview && (
        <>
          <DiscoveryNav active={view} network={network} />
          <Coverage data={intel.data?.data} error={!!intel.error} />
        </>
      )}
      {view === "signals" && <Underlyings />}
      {view === "signals" ? (
        <SignalsExperience
          intel={intel.data?.data}
          rows={rows}
          network={network}
        />
      ) : (
        <>
          <div
            className="discovery-categories"
            role="group"
            aria-label="Market categories"
          >
            <button
              aria-label="All markets"
              aria-pressed={category === "All markets"}
              className={category === "All markets" ? "selected" : ""}
              onClick={() => setCategory("All markets")}
            >
              <Flame size={16} /> Trending
            </button>
            {categories.map((c) => (
              <button
                key={c}
                aria-pressed={category === c}
                className={category === c ? "selected" : ""}
                onClick={() => setCategory(c)}
              >
                <MarketIcon category={c} />
                {c}
              </button>
            ))}
          </div>
          <div className="discovery-toolbar">
            <label className="filter-check">
              <input
                type="checkbox"
                checked={grouped}
                onChange={(e) => setGrouped(e.target.checked)}
              />{" "}
              Grouped questions
            </label>
            <select
              aria-label="Market lifecycle"
              value={status}
              onChange={(e) => setStatus(e.target.value)}
            >
              <option value="all">All statuses</option>
              <option value="observed-active">Active · observed books</option>
              <option value="reported-settled">Reported settled</option>
              <option value="unknown">Unknown status</option>
            </select>
            <Link
              aria-label="Card view"
              href={`/markets?view=cards&network=${network}`}
            >
              ▦ Cards
            </Link>
            <Link
              aria-label="List view"
              href={`/markets?view=table&network=${network}`}
            >
              ☷ Table
            </Link>
            <label>
              Sort{" "}
              <select
                aria-label="Sort markets"
                value={sort}
                onChange={(e) => setSort(e.target.value)}
              >
                {[
                  ["name", "Market name"],
                  ["deadline", "Verified event time"],
                  ["depth", "Observed bid notional"],
                  ["spread", "Observed spread"],
                  ["midpoint", "Indicative midpoint"],
                  ["movement", "Recorded movement"],
                ].map(([v, l]) => (
                  <option key={v} value={v}>
                    {l}
                  </option>
                ))}
                <option disabled>Reported volume · unavailable</option>
              </select>
            </label>
          </div>
          {query.isLoading ? (
            <Loading />
          ) : query.error ? (
            <ErrorState retry={() => query.refetch()} />
          ) : (
            <>
              {!overview && (
                <div className="results-bar">
                  <span>
                    {all.length} market definitions · {filtered.length} match
                  </span>
                  {query.data && <Provenance {...query.data} />}
                </div>
              )}
              {overview && (
                <>
                  <div className="discovery-section-title">
                    <h2>
                      {category === "All markets"
                        ? "Trending markets"
                        : category + " markets"}
                    </h2>
                    <span>From available market observations</span>
                    <a href="#more-markets">
                      View all markets <ArrowRight size={14} />
                    </a>
                  </div>
                  <div className="discovery-grid featured-observed">
                    {featuredCards.map(({ group, market }) =>
                      group ? (
                        <GroupCard
                          key={"q" + group.id}
                          group={group}
                          rows={rows}
                          network={network}
                        />
                      ) : (
                        <MarketCard
                          key={market.id}
                          m={market}
                          row={rows.find((r) => r.market.id === market.id)}
                          network={network}
                          selected={featured?.id === market.id}
                          volume={
                            featured?.id === market.id
                              ? featureVolume
                              : undefined
                          }
                          feature={() => {
                            setSelection({ network, id: market.id });
                            document
                              .getElementById("featured-market")
                              ?.scrollIntoView({ block: "start" });
                          }}
                        />
                      ),
                    )}
                  </div>
                  {featured && (
                    <div id="featured-market">
                      <MarketPreview
                        key={network + ":" + featured.id}
                        market={featured}
                        activity={featureActivity.data}
                        volume={featureVolume}
                        network={network}
                        upstream={query.data?.mode === "upstream"}
                      />
                    </div>
                  )}
                  <div className="discovery-section-title">
                    <h2>Explore markets</h2>
                    <a href="#more-markets">
                      View all markets <ArrowRight size={14} />
                    </a>
                  </div>
                  <div className="market-explore">
                    {categories.map((c) => (
                      <button
                        key={c}
                        onClick={() => {
                          setCategory(c);
                          document
                            .getElementById("more-markets")
                            ?.scrollIntoView({ block: "start" });
                        }}
                      >
                        <MarketIcon category={c} />
                        <span>
                          <b>{c}</b>
                          <small>
                            {all.filter((m) => m.category === c).length} markets
                          </small>
                        </span>
                      </button>
                    ))}
                  </div>
                  <div id="more-markets" className="discovery-section-title">
                    <h2>More markets</h2>
                    <span>
                      {filtered.length} of {all.length} market definitions
                    </span>
                  </div>
                </>
              )}
              {view === "catalysts" ? (
                <Catalysts markets={filtered} rows={rows} network={network} />
              ) : view === "activity" ? (
                <Activity rows={rows} network={network} />
              ) : view !== "cards" ? (
                <MarketTable
                  markets={pageMarkets}
                  featureId={featured?.id}
                  featureVolume={featureVolume}
                  rows={rows}
                  network={network}
                />
              ) : (
                <>
                  <div className="discovery-section-title">
                    <h2>Market catalogue</h2>
                    <span>
                      {grouped
                        ? "Related question outcomes"
                        : "Binary markets & grouped questions"}
                    </span>
                  </div>
                  <div className="discovery-grid">
                    {visibleCards.map(({ group, market: m }) =>
                      group ? (
                        <GroupCard
                          key={"q" + group.id}
                          group={group}
                          rows={rows}
                          network={network}
                        />
                      ) : (
                        <MarketCard
                          key={m.id}
                          m={m}
                          row={rows.find((r) => r.market.id === m.id)}
                          network={network}
                        />
                      ),
                    )}
                  </div>
                </>
              )}
              {!special && (
                <div className="discovery-pagination">
                  <button
                    disabled={page <= 1}
                    onClick={() => setPage(page - 1)}
                  >
                    Previous
                  </button>
                  <span>
                    Page {page} of {Math.max(1, Math.ceil(pageCount / perPage))}{" "}
                    · {perPage} entries per page
                  </span>
                  <button
                    disabled={page * perPage >= pageCount}
                    onClick={() => setPage(page + 1)}
                  >
                    Next
                  </button>
                </div>
              )}
              {overview && (
                <details className="market-data-details">
                  <summary>Data coverage and market tools</summary>
                  <Coverage data={intel.data?.data} error={!!intel.error} />
                  {query.data && <Provenance {...query.data} />}
                  <DiscoveryNav active={view} network={network} />
                </details>
              )}
              {!filtered.length && (
                <div className="empty">
                  <h3>No markets match your search.</h3>
                  <button
                    onClick={() => {
                      setSearch("");
                      setCategory("All markets");
                      setStatus("all");
                      setGrouped(false);
                    }}
                  >
                    Clear filters
                  </button>
                </div>
              )}
            </>
          )}
        </>
      )}
    </div>
  );
}
function MarketTable({
  markets,
  rows,
  network,
  featureId,
  featureVolume,
}: {
  markets: Market[];
  rows: Row[];
  network: string;
  featureId?: string;
  featureVolume?: string;
}) {
  return (
    <div className="financial-scroll">
      <table className="discovery-table">
        <caption className="sr-only">
          Markets with indicative side prices
        </caption>
        <thead>
          <tr>
            {[
              "Market",
              "Category",
              "Midpoint",
              "24h volume",
              "Resolution / expiry",
              "Trade",
            ].map((v) => (
              <th key={v}>{v}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {markets.map((m) => {
            const r = rows.find((r) => r.market.id === m.id);
            return (
              <tr key={m.id}>
                <td>
                  <Link
                    className="market-row discovery-market-link"
                    href={marketLink(m, network)}
                  >
                    <MarketIcon
                      category={m.category}
                      symbol={m.underlying?.symbol}
                    />
                    {marketQuestion(m)}
                    <span className="sr-only">#{m.id}</span>
                  </Link>
                </td>
                <td>
                  <span className="market-category-label">{m.category}</span>
                </td>
                <td>
                  {probabilityText(visibleMetric(r, "midpoint"))}
                  <small>
                    {discoverySide(m, 0)}
                    {quoteWarning(r) ? " · Unreliable" : ""}
                  </small>
                </td>
                <td>
                  {m.id === featureId
                    ? (featureVolume ?? "Unavailable")
                    : "Unavailable"}
                </td>
                <td>{marketDeadline(m)}</td>
                <td>
                  <Link
                    className="market-trade"
                    href={marketLink(m, network, 0, true)}
                    aria-label={"Trade " + marketQuestion(m)}
                  >
                    Trade
                  </Link>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
function Catalysts({
  markets,
  rows,
  network,
}: {
  markets: Market[];
  rows: Row[];
  network: string;
}) {
  const [window, set] = useState("7d");
  const now = useNow();
  const events = markets
    .filter(
      (m) =>
        m.catalyst &&
        Date.parse(m.catalyst.time) > now &&
        (window === "all" ||
          Date.parse(m.catalyst.time) - now <=
            (window === "24h" ? 86400000 : 604800000)),
    )
    .sort(
      (a, b) => Date.parse(a.catalyst!.time) - Date.parse(b.catalyst!.time),
    );
  return (
    <section className="discovery-card catalyst-radar">
      <div className="panel-heading">
        <div>
          <h2>Catalyst radar</h2>
          <p className="micro">
            Verified template events, in UTC. Event time is separate from
            settlement.
          </p>
        </div>
        <select
          aria-label="Catalyst window"
          value={window}
          onChange={(e) => set(e.target.value)}
        >
          <option value="24h">Next 24 hours</option>
          <option value="7d">Next seven days</option>
          <option value="all">All available</option>
        </select>
      </div>
      {events.slice(0, 100).map((m) => {
        const row = rows.find((r) => r.market.id === m.id),
          c = m.catalyst!;
        const seconds = Math.max(
          0,
          Math.floor((Date.parse(c.time) - now) / 1000),
        );
        return (
          <div className="catalyst-row" key={m.id}>
            <div className="catalyst-countdown">
              {now
                ? `${Math.floor(seconds / 3600)}h ${Math.floor((seconds % 3600) / 60)}m`
                : "—"}
              <small>{m.category}</small>
            </div>
            <div>
              <Link href={marketLink(m, network)}>{marketName(m)} ↗</Link>
              <p>
                {c.kind} · {new Date(c.time).toUTCString()}
              </p>
              <small>{c.evidence}</small>
            </div>
            <div className="card-outcomes">
              {m.sides.map((_, side) => (
                <Outcome
                  key={side}
                  m={m}
                  side={side}
                  row={row}
                  network={network}
                />
              ))}
            </div>
            <span className="micro">
              Bid depth {numberText(metric(row, "bidNotional"), 2)} · move{" "}
              <Movement
                value={row?.movement}
                text={numberText(row?.movement, 2)}
                suffix=" pp"
              />
            </span>
          </div>
        );
      })}
      {!events.length && (
        <div className="empty">
          No verified upcoming events in this window. Markets with unknown event
          times remain in the catalogue.
        </div>
      )}
      <p className="micro">
        Showing at most 100 chronological events. Scheduled times may change; no
        expiry implies confirmed settlement.
      </p>
    </section>
  );
}
function Activity({ rows, network }: { rows: Row[]; network: string }) {
  const now = useNow();
  const entries = rows
    .flatMap((r) => r.history.map((p, i) => ({ r, p, prev: r.history[i - 1] })))
    .sort((a, b) => Number(b.p.time) - Number(a.p.time))
    .slice(0, 100);
  return (
    <section className="discovery-card">
      <h2>Quote activity</h2>
      <p className="micro">
        Actual sampled source observations. Order-book changes are not executed
        trades.
      </p>
      <div className="financial-scroll">
        <table className="discovery-table">
          <caption>Bounded observed quote activity</caption>
          <thead>
            <tr>
              {[
                "Market",
                "Outcome",
                "Type",
                "Previous midpoint",
                "Observed midpoint",
                "Source time UTC",
                "Age",
                "Provenance",
              ].map((v) => (
                <th key={v}>{v}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {entries.map(({ r, p, prev }) => (
              <tr key={r.encoding + ":" + p.time}>
                <td>
                  <Link href={marketLink(r.market, network)}>
                    {marketName(r.market)}
                  </Link>
                </td>
                <td>{discoverySide(r.market, 0)}</td>
                <td>Quote observation</td>
                <td>{probabilityText(prev?.metrics.midpoint)}</td>
                <td>{probabilityText(p.metrics.midpoint)}</td>
                <td>{new Date(Number(p.time)).toISOString()}</td>
                <td>
                  {r.state === "historical fixture"
                    ? "Historical"
                    : age(p.receivedAt, now || Date.now())}
                </td>
                <td>
                  Hyperliquid ·{" "}
                  {r.state === "historical fixture"
                    ? "historical fixture"
                    : "recorded public quote"}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!entries.length && (
        <div className="empty">
          No recorded quote activity yet. Coverage begins with actual
          observations.
        </div>
      )}
    </section>
  );
}
const presets = [
  ["scan", "Scan markets"],
  ["liquidity", "Audit liquidity"],
  ["compare", "Compare related outcomes"],
  ["movement", "Investigate probability movements"],
  ["catalysts", "Analyse upcoming catalysts"],
  ["costs", "Estimate execution costs"],
  ["concentration", "Inspect concentrated levels"],
  ["market", "Research a market"],
];
export function ResearchDesk({
  network,
  rows,
  selected,
  ai,
}: {
  network: string;
  rows: Row[];
  selected?: string;
  ai?: string;
}) {
  const [preset, setPreset] = useState("scan"),
    [market, setMarket] = useState(selected || ""),
    [question, setQuestion] = useState(""),
    [pending, setPending] = useState(false),
    [result, setResult] = useState<null | {
      summary: string;
      findings: string[];
      mode: string;
      analysis: string;
      providerStatus: string;
      tools: unknown[];
      limitations: string[];
    }>(null),
    [error, setError] = useState(""),
    [augment, setAugment] = useState(false);
  useEffect(() => {
    setMarket(selected || "");
    setResult(null);
    setError("");
  }, [selected, network]);
  useEffect(() => () => controller.current?.abort(), []);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => {
    controller.current?.abort();
    controller.current = null;
    setPending(false);
    setResult(null);
    setError("");
  }, [network, preset, market, question, augment]);
  async function run(e: React.FormEvent) {
    e.preventDefault();
    controller.current?.abort();
    const c = new AbortController();
    controller.current = c;
    setPending(true);
    setError("");
    setResult(null);
    try {
      const q = new URLSearchParams({ network, preset, question });
      if (market) q.set("market", market);
      const r = await fetch("/api/research?" + q, {
        method: augment ? "POST" : "GET",
        signal: c.signal,
      });
      if (!r.ok)
        throw Error(
          r.status === 429
            ? "Research request limit reached. Retry shortly."
            : "Research unavailable for this request.",
        );
      const raw = z
        .object({
          network: z.string(),
          summary: z.string(),
          findings: z.array(z.string()).max(10),
          mode: z.enum(["deterministic", "ai-assisted"]),
          analysis: z.string(),
          providerStatus: z.string(),
          tools: z.array(z.unknown()).max(2),
          limitations: z.array(z.string()),
          execution: z.literal("disabled"),
        })
        .parse(await r.json());
      if (raw.network !== network) throw Error("Research network mismatch");
      if (!c.signal.aborted && controller.current === c) setResult(raw);
    } catch (e) {
      if (!c.signal.aborted)
        setError(e instanceof Error ? e.message : "Research unavailable");
    } finally {
      if (controller.current === c) setPending(false);
    }
  }
  return (
    <section id="research-desk" className="discovery-card research-desk">
      <div className="panel-heading">
        <h2>✧ Ask Kataret</h2>
        <span className="outline-tag">Read-only research</span>
      </div>
      <p>Understand the observed market. Start with the evidence.</p>
      <div className="research-presets">
        {presets.map(([v, l]) => (
          <button
            key={v}
            aria-pressed={preset === v}
            onClick={() => setPreset(v)}
          >
            {l}
          </button>
        ))}
      </div>
      <form onSubmit={run}>
        <label>
          Market scope
          <select
            aria-label="Research market"
            value={market}
            onChange={(e) => setMarket(e.target.value)}
          >
            <option value="">Observed subset</option>
            {rows.map((r) => (
              <option key={r.market.id} value={r.market.id}>
                {marketName(r.market)}
              </option>
            ))}
          </select>
        </label>
        <label className="research-question">
          Your research question
          <textarea
            aria-label="Ask Kataret question"
            maxLength={600}
            value={question}
            onChange={(e) => {
              const v = e.target.value;
              setQuestion(v);
              const lower = v.toLowerCase();
              if (/slippage|cost/.test(lower)) setPreset("costs");
              else if (/liquidity|spread/.test(lower)) setPreset("liquidity");
              else if (/compare|related/.test(lower)) setPreset("compare");
              else if (/catalyst|deadline/.test(lower)) setPreset("catalysts");
              else if (/momentum|movement|probability/.test(lower))
                setPreset("movement");
            }}
            placeholder="Which observed markets have the tightest spreads?"
          />
        </label>
        <div className="research-submit">
          <span className="micro">
            {ai || "Deterministic evidence · optional AI unavailable"}
          </span>
          <button type="submit" disabled={pending}>
            {pending ? "Analysing…" : "Research →"}
          </button>
          {pending && (
            <button
              type="button"
              onClick={() => {
                controller.current?.abort();
                controller.current = null;
                setPending(false);
              }}
            >
              Cancel
            </button>
          )}
        </div>
        {ai?.startsWith("Optional AI configured") && (
          <label className="filter-check">
            <input
              type="checkbox"
              checked={augment}
              onChange={(e) => setAugment(e.target.checked)}
            />{" "}
            Request optional AI interpretation (authorized provider)
          </label>
        )}
      </form>
      {error && <p role="alert">{error}</p>}
      {result && (
        <div className="research-results" aria-label="Research results">
          <span className="eyebrow">
            {result.mode === "deterministic"
              ? "DETERMINISTIC TOOL REPORT"
              : "AI-ASSISTED RESEARCH"}
          </span>
          <h3>{presets.find((p) => p[0] === preset)?.[1]}</h3>
          <p>{result.summary}</p>
          <ul className="research-findings">
            {result.findings.map((v, i) => (
              <li key={i}>{v}</li>
            ))}
          </ul>
          {result.analysis && (
            <div>
              <h4>Model interpretation</h4>
              <p>{result.analysis}</p>
            </div>
          )}
          <p className="micro">{result.providerStatus}</p>
          <details>
            <summary>
              Inspect tool evidence · {result.tools.length} bounded calls
            </summary>
            <pre>{JSON.stringify(result.tools, null, 2)}</pre>
          </details>
          <ul>
            {result.limitations.map((v) => (
              <li key={v}>{v}</li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
import { useRef } from "react";
export function SignalCard({
  signal: s,
  rows,
  network,
  onAnalyse,
}: {
  signal: Signal;
  rows: Row[];
  network: string;
  onAnalyse?: (id: string) => void;
}) {
  const [shared, setShared] = useState("");
  const row = rows.find((r) => r.market.id === s.outcome);
  const current = metric(row, "midpoint");
  const change = movementPP(current, s.reference.metrics.midpoint);
  const state =
    s.status === "active" && !rowUsable(row) ? "unavailable" : s.status;
  const link = `/signals/${s.id}?network=${network}`;
  return (
    <article
      className={`signal-card ${s.type.includes("withdrawal") || s.type.includes("expansion") ? "negative-signal" : ""}`}
    >
      <div className="signal-meta">
        <span className="signal-type">{labels[s.type] || s.type}</span>
        {s.source === "controlled_test" && (
          <span className="signal-type">Controlled test scenario</span>
        )}
        <span>{s.market.category}</span>
        <time dateTime={s.createdAt}>
          {new Date(s.createdAt).toUTCString()}
        </time>
        <span className="signal-state">{state}</span>
      </div>
      <h2>
        <Link href={link}>{s.headline}</Link>
      </h2>
      <Link className="signal-market" href={marketLink(s.market, network)}>
        {marketName(s.market)} ·{" "}
        <span data-outcome={outcomeIdentity(discoverySide(s.market, 0))}>
          {discoverySide(s.market, 0)}
        </span>{" "}
        ↗
      </Link>
      <p>{s.explanation}</p>
      <p className="signal-risk">Risk · {s.risk}</p>
      <div className="signal-metrics">
        {[
          ["REFERENCE MID", probabilityText(s.reference.metrics.midpoint)],
          ["CURRENT MID", probabilityText(current)],
          ["MOVEMENT", numberText(change, 2) + " pp"],
          [
            "REFERENCE SPREAD",
            numberText(s.reference.metrics.spreadBps, 2) + " bps",
          ],
          ["CURRENT SPREAD", numberText(metric(row, "spreadBps"), 2) + " bps"],
          [
            "BID DEPTH",
            numberText(metric(row, "bidNotional"), 2) +
              " " +
              (s.market.quote || ""),
          ],
        ].map(([l, v]) => (
          <div key={l}>
            <span>{l}</span>
            <b>
              {l === "MOVEMENT" ? (
                <Movement
                  value={change}
                  text={numberText(change, 2)}
                  suffix=" pp"
                />
              ) : (
                v
              )}
            </b>
          </div>
        ))}
      </div>
      <div className="signal-evaluation">
        <span>
          Window{" "}
          {Math.round(
            (Date.parse(s.trigger.receivedAt) -
              Date.parse(s.reference.receivedAt)) /
              1000,
          )}
          s · evaluation after 30m
        </span>
        <span>{freshnessOfSignal(s, rows)}</span>
      </div>
      {
        <p className="micro">
          Hypothetical reference-to-evaluation midpoint return:{" "}
          <Movement
            value={s.performance}
            text={numberText(s.performance, 2)}
            suffix="%"
          />
          . Excludes fees and slippage; not trading P&amp;L or a forecast.
        </p>
      }
      <details className="signal-evidence">
        <summary>Original evidence & calculation</summary>
        <p className="micro">
          Open the signal headline for the full stored evidence and subsequent
          observations.
        </p>
        <p>{s.formula}</p>
        <p>
          Source:{" "}
          {s.source === "controlled_test"
            ? "Controlled test-only quotes"
            : "Hyperliquid public quote observations"}
          . Volume unavailable. Signal evaluation is separate from settlement.
        </p>
        <pre>
          {JSON.stringify(
            {
              id: s.id,
              reference: s.reference,
              trigger: s.trigger,
              relatedEvidence: s.relatedEvidence,
              evaluation: s.evaluation,
              subsequent: s.subsequent,
            },
            null,
            2,
          )}
        </pre>
      </details>
      <div className="signal-actions">
        <Link href={marketLink(s.market, network)}>Inspect market ↗</Link>
        {onAnalyse ? (
          <button
            onClick={() => {
              onAnalyse(s.outcome);
              document
                .getElementById("research-desk")
                ?.scrollIntoView({ behavior: "smooth" });
            }}
          >
            Analyse signal
          </button>
        ) : (
          <Link
            href={`/markets?view=signals&network=${network}&market=${s.outcome}#research-desk`}
          >
            Analyse signal
          </Link>
        )}
        <Link href={marketLink(s.market, network, 0, true)}>Prepare draft</Link>
        <button
          onClick={async () => {
            const url = location.origin + link;
            try {
              await navigator.clipboard.writeText(url);
              setShared("Link copied");
            } catch {
              setShared(url);
            }
          }}
        >
          Share
        </button>
      </div>
      {shared && (
        <p role="status" className="micro">
          {shared}
        </p>
      )}
    </article>
  );
}
function SignalsExperience({
  intel,
  rows,
  network,
}: {
  intel?: Intel;
  rows: Row[];
  network: string;
}) {
  const params = useSearchParams();
  const [category, setCategory] = useState("All"),
    [type, setType] = useState("all"),
    [state, setState] = useState("all"),
    [order, setOrder] = useState("newest"),
    [selected, setSelected] = useState(params.get("market") || "");
  useEffect(() => {
    setSelected(params.get("market") || "");
  }, [network, params]);
  const signals = (intel?.signals || [])
    .filter(
      (s) =>
        (category === "All" || s.market.category === category) &&
        (type === "all" || s.type === type) &&
        (state === "all" ||
          (state === "unavailable"
            ? s.status === "active" &&
              !rowUsable(rows.find((r) => r.market.id === s.outcome))
            : s.status === state)),
    )
    .sort(
      (a, b) =>
        (Date.parse(b.createdAt) - Date.parse(a.createdAt)) *
        (order === "newest" ? 1 : -1),
    );
  const inspect = [...rows]
    .filter(rowUsable)
    .sort((a, b) => {
      const av = metric(a, "quality"),
        bv = metric(b, "quality");
      return av && bv
        ? -decimalCompare(av, bv)
        : av
          ? -1
          : bv
            ? 1
            : a.market.id.localeCompare(b.market.id);
    })
    .slice(0, 4);
  return (
    <>
      <div className="signal-overview">
        <div>
          <h2>Market signals</h2>
          <p>Evidence first. Interpretation second.</p>
        </div>
        <div className="heading-stats">
          <span>
            ACTIVE{" "}
            <b>
              {intel?.signals.filter((s) => s.status === "active").length ?? 0}
            </b>
          </span>
          <span>
            RESOLVED{" "}
            <b>
              {intel?.signals.filter((s) => s.status === "resolved").length ??
                0}
            </b>
          </span>
          <span>
            LAST SCAN{" "}
            <b>
              {intel?.lastScan && !intel.lastScan.startsWith("0001")
                ? new Date(intel.lastScan).toUTCString()
                : "Waiting for observations"}
            </b>
          </span>
        </div>
      </div>
      <div className="research-layout">
        <ResearchDesk
          network={network}
          rows={rows}
          selected={selected}
          ai={intel?.ai}
        />
        <aside className="discovery-card inspection-panel">
          <h2>Worth inspecting</h2>
          <p className="micro">
            Fresh observed books, highest complete quality score first. No
            return forecast.
          </p>
          {inspect.map((r) => (
            <div className="inspection-row" key={r.market.id}>
              <div>
                <Link href={marketLink(r.market, network)}>
                  {marketName(r.market)}
                </Link>
                <p>
                  {numberText(metric(r, "spreadBps"), 2)} bps · score{" "}
                  {numberText(metric(r, "quality"), 1)}
                </p>
              </div>
              <button
                onClick={() => {
                  setSelected(r.market.id);
                  document.getElementById("research-desk")?.scrollIntoView();
                }}
              >
                Audit
              </button>
            </div>
          ))}
          {!inspect.length && <p>Fresh observed books will appear here.</p>}
          <Link href={`/markets?view=catalysts&network=${network}`}>
            Upcoming catalysts ↗
          </Link>
        </aside>
      </div>
      <div className="signal-ledger-heading">
        <div>
          <span className="eyebrow">PERSISTENT SIGNAL LEDGER</span>
          <p className="micro">
            Original evidence stays fixed. No directional recommendations or
            claimed win rates.
          </p>
        </div>
        <div className="signal-filters">
          <select
            aria-label="Signal category"
            value={category}
            onChange={(e) => setCategory(e.target.value)}
          >
            {["All", "Sports", "Crypto", "Macro", "Technology", "Other"].map(
              (c) => (
                <option key={c}>{c}</option>
              ),
            )}
          </select>
          <select
            aria-label="Signal type"
            value={type}
            onChange={(e) => setType(e.target.value)}
          >
            <option value="all">All signal types</option>
            {Object.entries(labels).map(([v, l]) => (
              <option key={v} value={v}>
                {l}
              </option>
            ))}
          </select>
          <select
            aria-label="Signal status"
            value={state}
            onChange={(e) => setState(e.target.value)}
          >
            {["all", "active", "resolved", "expired", "unavailable"].map(
              (v) => (
                <option key={v}>{v}</option>
              ),
            )}
          </select>
          <select
            aria-label="Signal order"
            value={order}
            onChange={(e) => setOrder(e.target.value)}
          >
            <option value="newest">Newest first</option>
            <option value="oldest">Oldest first</option>
          </select>
        </div>
      </div>
      <div className="signal-grid">
        {signals.slice(0, 48).map((s) => (
          <SignalCard
            key={s.id}
            signal={s}
            rows={rows}
            network={network}
            onAnalyse={setSelected}
          />
        ))}
      </div>
      {!signals.length && (
        <div className="discovery-card empty">
          <h2>No evidence-backed signals in this selection.</h2>
          <p>
            The scanner needs comparable fresh observations and a threshold
            crossing. It will not manufacture a signal to fill the ledger.
          </p>
        </div>
      )}
      <p className="micro">
        At most 48 cards shown · {intel?.signalLimit || 96} retained signals ·{" "}
        {intel?.retentionDays || 7}-day age retention, oldest capacity eviction.
        Evaluation prices are hypothetical; settlement is reported separately.
      </p>
    </>
  );
}
export function SignalDetail() {
  const params = useSearchParams();
  const { network, setNetwork } = useNetwork();
  const path = usePathname();
  const id = path.split("/").at(-1) || "";
  useEffect(() => {
    const n = params.get("network");
    if (n === "mainnet" || n === "testnet") setNetwork(n);
  }, [params, setNetwork]);
  const q = useQuery({
    queryKey: ["signal", network, id],
    queryFn: ({ signal }) => getIntelligence(network, signal, id),
    refetchInterval: 5000,
  });
  const signal = q.data?.data.signals[0];
  return (
    <div className="workspace discovery">
      <Link href={`/markets?view=signals&network=${network}`}>
        ← Signal ledger
      </Link>
      <h1>
        Signal evidence<span className="accent">.</span>
      </h1>
      {q.isLoading ? (
        <Loading />
      ) : q.error ? (
        <ErrorState retry={() => q.refetch()} />
      ) : signal ? (
        <>
          <Underlyings market={signal.market} />
          <SignalCard
            signal={signal}
            rows={q.data!.data.rows}
            network={network}
          />
          <ResearchDesk
            network={network}
            rows={q.data!.data.rows}
            selected={signal.outcome}
            ai={q.data!.data.ai}
          />
        </>
      ) : (
        <div className="empty">
          Signal unavailable in this network or outside the transparent
          retention window.
        </div>
      )}
    </div>
  );
}
import { usePathname } from "next/navigation";
export function Liquidity() {
  const { network, setNetwork } = useNetwork();
  const params = useSearchParams();
  useEffect(() => {
    const n = params.get("network");
    if (n === "mainnet" || n === "testnet") setNetwork(n);
  }, [params, setNetwork]);
  const q = useIntelligence();
  const rows = q.data?.data.rows || [];
  const [category, setCategory] = useState("All"),
    [sort, setSort] = useState("quality"),
    [size, setSize] = useState("100"),
    [selected, setSelected] = useState<string[]>([]);
  useEffect(() => setSelected([]), [network]);
  const fresh = rows.filter(rowUsable);
  const rank = [...rows]
    .filter((r) => category === "All" || r.market.category === category)
    .sort((a, b) => {
      const av =
          sort === "bidNotional" && a.market.quote !== "USDC"
            ? undefined
            : metric(a, sort),
        bv =
          sort === "bidNotional" && b.market.quote !== "USDC"
            ? undefined
            : metric(b, sort);
      if (!av) return bv ? 1 : 0;
      if (!bv) return -1;
      return decimalCompare(av, bv) * (sort === "spreadBps" ? 1 : -1);
    });
  const reference = (r: Row) => {
    const b = rowUsable(r) ? r.latest?.book : null;
    const amount = b?.bestAsk ? quantityFromQuote(size, b.bestAsk) : null;
    return b && amount ? estimateFill(b, "buy", amount) : null;
  };
  const comparable = rows.filter((r) => selected.includes(r.market.id));
  const quotes = new Set(comparable.map((r) => r.market.quote || "Unknown"));
  const ranked = (key: string, desc = false) =>
    fresh
      .filter((r) => metric(r, key) !== undefined)
      .sort(
        (a, b) =>
          decimalCompare(metric(a, key)!, metric(b, key)!) * (desc ? -1 : 1),
      );
  const spreadChanges = fresh
    .map((row) => {
      const last = row.latest;
      const ref = row.history.find(
        (p) =>
          last &&
          Date.parse(last.receivedAt) - Date.parse(p.receivedAt) >= 10000 &&
          Date.parse(last.receivedAt) - Date.parse(p.receivedAt) <= 300000 &&
          p.metrics.spreadBps !== undefined,
      );
      return {
        row,
        change:
          last?.metrics.spreadBps !== undefined && ref
            ? decimalSubtract(last.metrics.spreadBps, ref.metrics.spreadBps)
            : undefined,
      };
    })
    .filter((v): v is { row: Row; change: string } => v.change !== undefined);
  const improved = spreadChanges
    .filter((v) => decimalCompare(v.change, "0") < 0)
    .sort((a, b) => decimalCompare(a.change, b.change))[0];
  const worsened = spreadChanges
    .filter((v) => decimalCompare(v.change, "0") > 0)
    .sort((a, b) => decimalCompare(b.change, a.change))[0];
  const opportunities = (
    [
      {
        label: "Tightest observed spread",
        row: ranked("spreadBps")[0],
        key: "spreadBps",
        unit: "bps",
      },
      {
        label: "Widest observed spread",
        row: ranked("spreadBps", true)[0],
        key: "spreadBps",
        unit: "bps",
      },
      {
        label: "Concentrated displayed liquidity",
        row: ranked("concentration", true)[0],
        key: "concentration",
        unit: "%",
      },
      {
        label: "Lowest observed USDC bid depth",
        row: ranked("bidNotional").find((r) => r.market.quote === "USDC"),
        key: "bidNotional",
        unit: "USDC",
      },
      {
        label: "Improving observed spread",
        row: improved?.row,
        key: "spreadBps",
        unit: "bps change",
        value: improved?.change,
      },
      {
        label: "Deteriorating observed spread",
        row: worsened?.row,
        key: "spreadBps",
        unit: "bps change",
        value: worsened?.change,
      },
      {
        label: "Highest estimated buy slippage",
        row: ranked("slippageBps", true)[0],
        key: "slippageBps",
        unit: "bps",
      },
    ] as {
      label: string;
      row: Row | undefined;
      key: string;
      unit: string;
      value?: string;
    }[]
  ).filter(
    (
      x,
    ): x is {
      label: string;
      row: Row;
      key: string;
      unit: string;
      value?: string;
    } => !!x.row,
  );

  return (
    <div className="workspace discovery liquidity-page">
      <div className="discovery-heading">
        <div>
          <span className="eyebrow">OBSERVED EXECUTION CONDITIONS</span>
          <h1>
            Liquidity<span className="accent">.</span>
          </h1>
          <p>Compare the book before preparing your trade.</p>
        </div>
        <Link href={`/markets?view=signals&network=${network}`}>
          Ask Kataret ↗
        </Link>
      </div>
      <Coverage data={q.data?.data} error={!!q.error} />
      <div className="liquidity-summary">
        <div>
          <span>OBSERVED MARKETS</span>
          <strong>{rows.length}</strong>
        </div>
        <div>
          <span>FRESH BOOKS</span>
          <strong>{fresh.length}</strong>
        </div>
        <div>
          <span>TWO-SIDED BOOKS</span>
          <strong>
            {fresh.filter((r) => metric(r, "bookState") === "two-sided").length}
          </strong>
        </div>
        <div>
          <span>COMPLETE QUALITY SCORES</span>
          <strong>{fresh.filter((r) => metric(r, "quality")).length}</strong>
        </div>
      </div>
      <div className="liquidity-opportunities">
        {opportunities.map(({ row: r, label, key, unit, value }) => (
          <article className="discovery-card" key={label}>
            <span className="eyebrow">{label}</span>
            <h2>{marketName(r.market)}</h2>
            <strong>
              {value !== undefined ? (
                <Movement
                  value={value}
                  text={numberText(value, 2)}
                  suffix={" " + unit}
                />
              ) : (
                <>
                  {numberText(metric(r, key), 2)} {unit}
                </>
              )}
            </strong>
            <p>
              Bid notional {numberText(metric(r, "bidNotional"), 2)}{" "}
              {r.market.quote || ""} · largest level{" "}
              {numberText(metric(r, "concentration"), 2)}%
            </p>
            <p className="micro">
              {age(r.latest?.receivedAt)}. Analytical observation; no guaranteed
              market-maker return.
            </p>
            <Link href={marketLink(r.market, network)}>Inspect market ↗</Link>
          </article>
        ))}
      </div>
      <LiquidityDistributions rows={fresh} />
      <section className="discovery-card">
        <div className="panel-heading">
          <h2>Execution conditions</h2>
          <div className="signal-filters">
            <select
              aria-label="Liquidity category"
              value={category}
              onChange={(e) => setCategory(e.target.value)}
            >
              {["All", "Sports", "Crypto", "Macro", "Technology", "Other"].map(
                (c) => (
                  <option key={c}>{c}</option>
                ),
              )}
            </select>
            <select
              aria-label="Liquidity sort"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            >
              <option value="quality">Highest complete quality score</option>
              <option value="spreadBps">Tightest spread</option>
              <option value="bidNotional">Highest USDC bid notional</option>
              <option value="concentration">Highest concentration</option>
            </select>
            <select
              aria-label="Reference quote amount"
              value={size}
              onChange={(e) => setSize(e.target.value)}
            >
              {["25", "100", "250", "500", "1000", "2500"].map((v) => (
                <option key={v} value={v}>
                  {v} quote units
                </option>
              ))}
            </select>
          </div>
        </div>
        <div className="financial-scroll">
          <table className="discovery-table liquidity-table">
            <caption>
              Side-zero displayed books; complementary books are not combined
            </caption>
            <thead>
              <tr>
                {[
                  "Compare",
                  "Market / outcome",
                  "Category",
                  "Bid",
                  "Ask",
                  "Spread bps",
                  "Bid / ask shares",
                  "Bid / ask notional",
                  "Imbalance",
                  "Concentration",
                  "Slippage bps",
                  "Quality",
                  "Freshness",
                ].map((v) => (
                  <th key={v}>{v}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rank.map((r) => {
                const fill = reference(r);
                return (
                  <tr key={r.market.id}>
                    <td>
                      <input
                        type="checkbox"
                        aria-label={`Compare market ${r.market.id}`}
                        checked={selected.includes(r.market.id)}
                        disabled={
                          !selected.includes(r.market.id) &&
                          selected.length >= 4
                        }
                        onChange={(e) =>
                          setSelected(
                            e.target.checked
                              ? [...selected, r.market.id]
                              : selected.filter((id) => id !== r.market.id),
                          )
                        }
                      />
                    </td>
                    <td>
                      <Link href={marketLink(r.market, network)}>
                        {marketName(r.market)}
                      </Link>
                      <small>
                        {discoverySide(r.market, 0)} · #{r.market.id}
                      </small>
                    </td>
                    <td>{r.market.category}</td>
                    <td>{numberText(metric(r, "bestBid"))}</td>
                    <td>{numberText(metric(r, "bestAsk"))}</td>
                    <td>{numberText(metric(r, "spreadBps"), 2)}</td>
                    <td>
                      {numberText(metric(r, "bidDepth"), 2)} /{" "}
                      {numberText(metric(r, "askDepth"), 2)}
                    </td>
                    <td>
                      {numberText(metric(r, "bidNotional"), 2)} /{" "}
                      {numberText(metric(r, "askNotional"), 2)}{" "}
                      {r.market.quote || ""}
                    </td>
                    <td>{numberText(metric(r, "imbalance"), 2)}%</td>
                    <td>{numberText(metric(r, "concentration"), 2)}%</td>
                    <td>
                      {numberText(fill?.slippageBps, 2)}{" "}
                      {fill && fill.unfilled !== "0" ? "· partial" : ""}
                    </td>
                    <td>
                      <details>
                        <summary>{numberText(metric(r, "quality"), 1)}</summary>
                        <p>
                          40 × (1 − min(spread bps / 1000, 1)) + 40 × (1 −
                          min(100-unit buy slippage bps / 1000, 1)) + 20 × (1 −
                          concentration / 100). Requires a fresh two-sided book
                          and complete displayed fill. Not investment return.
                        </p>
                      </details>
                    </td>
                    <td>
                      {r.state} ·{" "}
                      {metric(r, "bookState") ||
                        r.latest?.metrics.bookState ||
                        "Unavailable"}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {!rows.length && (
          <div className="empty">
            Awaiting observed books. No rankings are inferred from metadata.
          </div>
        )}
      </section>
      <section className="discovery-card execution-comparison">
        <h2>Cross-market execution comparison</h2>
        <p className="micro">
          Select up to four markets. Reference buy size: {size} quote units per
          market. Fees excluded; no extrapolation or executable market order.
        </p>
        {quotes.size > 1 || quotes.has("Unknown") ? (
          <p role="alert">
            Selected quote currencies differ or are unknown. These reference
            sizes are not economically equivalent; choose markets with the same
            verified quote currency.
          </p>
        ) : (
          <div className="comparison-grid">
            {comparable.map((r) => {
              const fill = reference(r);
              return (
                <div key={r.market.id}>
                  <h3>{marketName(r.market)}</h3>
                  <dl>
                    {[
                      ["Filled shares", fill?.filled],
                      ["Unfilled shares", fill?.unfilled],
                      ["VWAP", fill?.vwap],
                      ["Slippage bps", fill?.slippageBps],
                      ["Ask depth", metric(r, "askDepth")],
                    ].map(([l, v]) => (
                      <div key={l}>
                        <dt>{l}</dt>
                        <dd>{numberText(v, 6)}</dd>
                      </div>
                    ))}
                  </dl>
                  <span className="micro">
                    {r.state} · {age(r.latest?.receivedAt)}
                  </span>
                </div>
              );
            })}
          </div>
        )}
        {!comparable.length && (
          <p>
            Select markets in the ranking table to inspect exact displayed-depth
            estimates.
          </p>
        )}
      </section>
      <section className="discovery-card">
        <h2>Recorded liquidity history</h2>
        <p className="micro">
          Actual sampled spread, displayed quantity and imbalance. Current book
          levels do not reconstruct past execution costs.
        </p>
        <div className="liquidity-history">
          {rows
            .filter((r) => r.history.length > 1)
            .slice(0, 4)
            .map((r) => (
              <div key={r.market.id}>
                <Link href={marketLink(r.market, network)}>
                  {marketName(r.market)}
                </Link>
                {["spread", "bidDepth", "imbalance", "slippageBps"].map(
                  (field) => (
                    <div key={field}>
                      <span className="micro">
                        {field} · {r.history.length} actual observations
                      </span>
                      <Spark row={r} field={field} />
                    </div>
                  ),
                )}
              </div>
            ))}
        </div>
        {!rows.some((r) => r.history.length > 1) && (
          <p>Not enough recorded liquidity observations yet.</p>
        )}
      </section>
    </div>
  );
}

function LiquidityDistributions({ rows }: { rows: Row[] }) {
  const groups = [
    {
      name: "Relative spread distribution",
      key: "spreadBps",
      bounds: ["100", "500", "1000"],
      unit: "bps",
      rows: rows.filter((r) => metric(r, "spreadBps") !== undefined),
    },
    {
      name: "Displayed USDC bid-notional distribution",
      key: "bidNotional",
      bounds: ["100", "1000", "10000"],
      unit: "USDC",
      rows: rows.filter(
        (r) =>
          r.market.quote === "USDC" && metric(r, "bidNotional") !== undefined,
      ),
    },
  ];
  return (
    <div className="liquidity-distributions">
      {groups.map((g) => {
        const counts = [0, 0, 0, 0];
        for (const r of g.rows) {
          const v = metric(r, g.key)!;
          const i = g.bounds.findIndex((b) => decimalCompare(v, b) < 0);
          counts[i < 0 ? 3 : i]++;
        }
        return (
          <section className="discovery-card" key={g.key}>
            <h2>{g.name}</h2>
            <p className="micro">
              {g.rows.length} comparable fresh side-zero books. Counts, not
              total market coverage.
            </p>
            {counts.map((n, i) => (
              <div className="distribution-row" key={i}>
                <span>
                  {i === 0
                    ? "below " + g.bounds[0]
                    : i === 3
                      ? g.bounds[2] + " and above"
                      : g.bounds[i - 1] + "–" + g.bounds[i]}{" "}
                  {g.unit}
                </span>
                <div>
                  <span
                    style={{
                      width:
                        (g.rows.length ? (n / g.rows.length) * 100 : 0) + "%",
                    }}
                  />
                </div>
                <b>{n}</b>
              </div>
            ))}
          </section>
        );
      })}
    </div>
  );
}
