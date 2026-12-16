"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import {
  Search,
  ArrowUpRight,
  LayoutGrid,
  List,
  ChevronDown,
} from "lucide-react";
import {
  useNetwork,
  Loading,
  ErrorState,
  Provenance,
} from "@/components/shell";
import { marketSchema, read, title } from "@/lib/api";
export default function Markets() {
  const { network, setNetwork } = useNetwork();
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("All markets");
  const [view, setView] = useState("list");
  const [grouped, setGrouped] = useState(false);
  const [page, setPage] = useState(1);
  useEffect(() => {
    const p = new URLSearchParams(location.search);
    if (p.get("network")) setNetwork(p.get("network")!);
    if (p.get("category")) setCategory(p.get("category")!);
  }, [setNetwork]);
  const query = useQuery({
    queryKey: ["markets", network],
    queryFn: ({ signal }) =>
      read(`/api/markets?network=${network}`, z.array(marketSchema), signal),
  });
  const markets =
    query.data?.data.filter(
      (m) =>
        (category === "All markets" || m.category === category) &&
        (!grouped || m.groups.length > 0) &&
        `${title(m)} ${m.name} ${m.description} ${m.id}`
          .toLowerCase()
          .includes(search.toLowerCase()),
    ) || [];
  return (
    <div className="workspace">
      <div className="page-heading">
        <div>
          <div className="eyebrow">EXPLORE THE POSSIBILITIES</div>
          <h1>
            Markets<span className="accent">.</span>
          </h1>
          <p>Every outcome begins with a question.</p>
        </div>
        <div className="source-note">
          Hyperliquid observations
          <br />
          <span>Read-only exploration</span>
        </div>
      </div>
      <div className="market-toolbar">
        <div className="searchbox">
          <Search size={18} />
          <input
            aria-label="Search markets"
            placeholder="Search markets, assets, questions…"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
          />
          <kbd>/</kbd>
        </div>
        <label className="filter-check">
          <input
            type="checkbox"
            checked={grouped}
            onChange={(e) => {
              setGrouped(e.target.checked);
              setPage(1);
            }}
          />{" "}
          Grouped questions
        </label>
        <div className="view-switch">
          <button
            aria-label="List view"
            aria-pressed={view === "list"}
            onClick={() => setView("list")}
          >
            <List size={18} />
          </button>
          <button
            aria-label="Card view"
            aria-pressed={view === "grid"}
            onClick={() => setView("grid")}
          >
            <LayoutGrid size={17} />
          </button>
        </div>
      </div>
      <div
        className="category-tabs"
        role="group"
        aria-label="Market categories"
      >
        {["All markets", "Crypto", "Sports", "Other"].map((c) => (
          <button
            key={c}
            className={category === c ? "selected" : ""}
            onClick={() => {
              setCategory(c);
              setPage(1);
            }}
          >
            {c}
          </button>
        ))}
      </div>
      {query.isLoading ? (
        <Loading />
      ) : query.error ? (
        <ErrorState retry={() => query.refetch()} />
      ) : (
        <>
          {query.data && (
            <div className="results-bar">
              <span>{markets.length} market definitions</span>
              <Provenance {...query.data} />
            </div>
          )}
          {markets.length === 0 ? (
            <div className="empty">
              <Search />
              <h3>No markets match your search.</h3>
              <p>Try a different asset, outcome ID, or category.</p>
              <button
                className="button secondary"
                onClick={() => {
                  setSearch("");
                  setCategory("All markets");
                  setGrouped(false);
                }}
              >
                Clear filters
              </button>
            </div>
          ) : (
            <div className={view === "grid" ? "market-grid" : "market-list"}>
              {view === "list" && (
                <div className="market-list-header">
                  <span>MARKET / QUESTION</span>
                  <span>OUTCOME SIDES</span>
                  <span>SOURCE</span>
                  <span />
                </div>
              )}
              {markets.slice((page - 1) * 20, page * 20).map((m) => (
                <Link
                  key={m.id}
                  href={`/markets/${m.id}`}
                  className="market-row"
                >
                  <div
                    className={`market-emblem ${m.category === "Sports" ? "sport" : ""}`}
                  >
                    {m.category === "Crypto"
                      ? "↗"
                      : m.category === "Sports"
                        ? "◒"
                        : "◇"}
                  </div>
                  <div className="market-title">
                    <h2>{title(m)}</h2>
                    <p>
                      {m.category} <span>·</span> #{m.id}
                      {m.groups.length > 0 ? " · Grouped question" : ""}
                    </p>
                  </div>
                  <div className="side-labels">
                    {m.sides.map((s, i) => (
                      <span key={i}>{s}</span>
                    ))}
                  </div>
                  <div className="market-network">
                    {network}
                    <small>Historical definition</small>
                  </div>
                  <ArrowUpRight size={17} />
                </Link>
              ))}
            </div>
          )}
          <div className="pagination">
            <span>
              Showing {markets.length ? (page - 1) * 20 + 1 : 0}–
              {Math.min(page * 20, markets.length)} of {markets.length}
            </span>
            <div>
              <button
                disabled={page === 1}
                onClick={() => setPage((p) => p - 1)}
              >
                Previous
              </button>
              <button
                disabled={page * 20 >= markets.length}
                onClick={() => setPage((p) => p + 1)}
              >
                Next <ArrowUpRight size={14} />
              </button>
            </div>
          </div>
        </>
      )}
      <div className="bottom-note">
        Market definitions are historical. Settlement status requires a separate
        report.
      </div>
    </div>
  );
}
