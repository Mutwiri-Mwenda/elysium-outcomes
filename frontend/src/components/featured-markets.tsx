"use client";
import { outcomeIdentity } from "@/lib/semantics";
import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { ArrowUpRight } from "lucide-react";
import { useNetwork, Loading, ErrorState } from "./shell";
import { marketSchema, read, displayMarketTitle, displaySide } from "@/lib/api";

export function useFeaturedMetadata() {
  const { network } = useNetwork();
  return useQuery({
    queryKey: ["markets", network],
    queryFn: ({ signal }) =>
      read(`/api/markets?network=${network}`, z.array(marketSchema), signal),
  });
}
export function HistoricalPreview() {
  const query = useFeaturedMetadata();
  const market =
    query.data?.data.find((m) => m.id === "62958") ??
    query.data?.data.find((m) => m.name === "template:binaryPrice");
  if (query.isLoading)
    return (
      <div className="preview-card">
        <span className="eyebrow">Loading market definition</span>
      </div>
    );
  if (!market)
    return (
      <div className="preview-card">
        <h2>Market preview unavailable</h2>
        <Link href="/markets" className="text-link">
          Explore definitions <ArrowUpRight size={16} />
        </Link>
      </div>
    );
  return (
    <Link href={`/markets/${market.id}`} className="preview-card">
      <div className="preview-top">
        <span className="mini-icon">↗</span>
        <span>
          {query.data?.mode === "fixture"
            ? "HISTORICAL MARKET"
            : "FEATURED MARKET"}
        </span>
        <ArrowUpRight size={16} />
      </div>
      <h2>{displayMarketTitle(market)}</h2>
      <div className="preview-outcomes">
        {market.sides.map((side, i) => (
          <span
            key={i}
            data-outcome={outcomeIdentity(displaySide(market, side))}
            title={`Protocol label: ${side}`}
          >
            {displaySide(market, side)}
            {i === 0 && <ArrowUpRight size={16} />}
          </span>
        ))}
      </div>
      <div className="preview-bottom">
        {query.data?.network} · Outcome {market.id}
        <span>View market ↗</span>
      </div>
    </Link>
  );
}
export function FeaturedMarkets() {
  const query = useFeaturedMetadata();
  const [category, setCategory] = useState("All markets");
  const candidates = [...(query.data?.data ?? [])].sort(
    (a, b) => Number(b.id === "62958") - Number(a.id === "62958"),
  );
  const markets = candidates
    .filter((m) => category === "All markets" || m.category === category)
    .slice(0, 5);
  return (
    <section className="featured-markets" aria-labelledby="featured-heading">
      <div className="featured-heading">
        <div>
          <span className="eyebrow">DISCOVER A DIFFERENT PERSPECTIVE</span>
          <h2 id="featured-heading">A question worth exploring.</h2>
        </div>
        <Link className="text-link" href="/markets">
          Explore all markets <ArrowUpRight size={17} />
        </Link>
      </div>
      <div
        className="category-tabs"
        role="group"
        aria-label="Featured market categories"
      >
        {["All markets", "Crypto", "Sports", "Other"].map((c) => (
          <button
            key={c}
            className={category === c ? "selected" : ""}
            aria-pressed={category === c}
            onClick={() => setCategory(c)}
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
          <div className="featured-table-head">
            <span>MARKET / QUESTION</span>
            <span>OUTCOMES</span>
            <span>SOURCE</span>
          </div>
          {markets.length === 0 && (
            <div className="empty">
              <h3>No definitions in this category.</h3>
            </div>
          )}
          {markets.map((m) => (
            <Link href={`/markets/${m.id}`} className="market-row" key={m.id}>
              <div
                className={`market-emblem ${m.category === "Sports" ? "sport" : ""}`}
              >
                {m.category === "Sports" ? "◒" : "↗"}
              </div>
              <div className="market-title">
                <h3>{displayMarketTitle(m)}</h3>
                <p>
                  {m.category} · #{m.id}
                  {m.groups.length ? " · Grouped question" : ""}
                </p>
              </div>
              <div className="side-labels">
                {m.sides.map((s, i) => (
                  <span
                    key={i}
                    data-outcome={outcomeIdentity(displaySide(m, s))}
                    title={`Protocol label: ${s}`}
                  >
                    {displaySide(m, s)}
                  </span>
                ))}
              </div>
              <div className="market-network">
                {query.data?.network}
                <small>Market</small>
              </div>
              <ArrowUpRight size={17} />
            </Link>
          ))}
          {query.data && (
            <div className="provenance">
              {query.data.mode === "fixture"
                ? "Historical data"
                : "Market data"}{" "}
              · {query.data.network}{" "}
              <Link href="/protocol-status">Data status</Link>
            </div>
          )}
        </>
      )}
    </section>
  );
}
