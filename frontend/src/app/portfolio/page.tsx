"use client";
import { PortfolioRisk } from "@/components/portfolio-risk";
import "./risk.css";
import { SessionOrders } from "@/components/session-orders";
import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { Search, ArrowUpRight, Wallet } from "lucide-react";
import {
  useNetwork,
  Loading,
  ErrorState,
  Provenance,
} from "@/components/shell";
import { available } from "@/lib/portfolio";
import { useWallet } from "@/components/wallet";
import { outcomeIdentity } from "@/lib/semantics";
import {
  read,
  marketSchema,
  displaySide,
  balanceSchema,
  sampleAddress,
} from "@/lib/api";
export default function Portfolio() {
  const { network } = useNetwork();
  const wallet = useWallet();
  const [address, setAddress] = useState("");
  const [lookup, setLookup] = useState("");
  const [walletRevision, setWalletRevision] = useState<number>();
  const submitted =
    walletRevision === undefined
      ? lookup
      : walletRevision === wallet.revision
        ? (wallet.owner ?? "")
        : "";
  const setSubmitted = (address: string) => {
    setWalletRevision(undefined);
    setLookup(address);
  };
  const [error, setError] = useState("");
  const [filter, setFilter] = useState("All assets");
  const query = useQuery({
    queryKey: ["balances", network, submitted],
    queryFn: ({ signal }) =>
      read(
        `/api/balances/${submitted}?network=${network}`,
        z.array(balanceSchema),
        signal,
      ),
    enabled: !!submitted,
    staleTime: 0,
    gcTime: 0,
  });
  const metadata = useQuery({
    queryKey: ["markets", network],
    queryFn: ({ signal }) =>
      read(`/api/markets?network=${network}`, z.array(marketSchema), signal),
    enabled: !!query.data?.data.some((b) => b.outcome !== undefined),
  });
  const outcomeLabel = (outcome: string, side?: string) => {
    const m = metadata.data?.data.find((m) => m.id === outcome);
    return m && (side === "0" || side === "1")
      ? displaySide(m, m.sides[Number(side)])
      : `Side ${side ?? "unavailable"}`;
  };
  const rows =
    query.data?.data.filter(
      (b) =>
        filter === "All assets" ||
        (filter === "Outcomes"
          ? b.outcome !== undefined
          : b.outcome === undefined),
    ) || [];
  return (
    <div className="workspace portfolio">
      <div className="page-heading">
        <div>
          <div className="eyebrow">YOUR PUBLIC ACCOUNT OBSERVATIONS</div>
          <h1>
            Portfolio<span className="accent">.</span>
          </h1>
          <p>A closer look at what’s held on Hyperliquid.</p>
        </div>
        <Wallet size={36} strokeWidth={1} />
      </div>
      <section className="lookup-panel">
        {wallet.owner && (
          <button
            className="button secondary"
            onClick={() => {
              setAddress(wallet.owner!);
              setWalletRevision(wallet.revision);
              setError("");
            }}
          >
            Use connected wallet
          </button>
        )}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (
              walletRevision !== undefined &&
              walletRevision !== wallet.revision
            )
              return;
            if (!/^0x[a-fA-F0-9]{40}$/.test(address)) {
              setError("Enter a 20-byte address starting with 0x.");
              return;
            }
            setError("");
            setSubmitted(address);
          }}
        >
          <label htmlFor="address">Public account address</label>
          <div className="address-field">
            <Search size={18} />
            <input
              id="address"
              value={
                walletRevision !== undefined &&
                walletRevision !== wallet.revision
                  ? ""
                  : address
              }
              onChange={(e) => {
                if (
                  walletRevision !== undefined &&
                  walletRevision !== wallet.revision
                )
                  setSubmitted("");
                setAddress(e.target.value);
              }}
              placeholder="0x…"
              spellCheck={false}
              aria-invalid={!!error}
              aria-describedby={error ? "address-error" : undefined}
            />
            <button className="button primary">
              View balances <ArrowUpRight size={16} />
            </button>
          </div>
          {error && (
            <p id="address-error" role="alert" className="form-error">
              {error}
            </p>
          )}
        </form>
        <button
          className="text-link"
          onClick={() => {
            setAddress(sampleAddress);
            setSubmitted(sampleAddress);
            setError("");
          }}
        >
          Explore captured account <ArrowUpRight size={14} />
        </button>
        <p className="small-note">
          Use your existing Hyperliquid address. No new account, deposit or
          transfer required.
        </p>
      </section>
      <SessionOrders
        network={network}
        owner={
          submitted && submitted.toLowerCase() === wallet.owner?.toLowerCase()
            ? wallet.owner
            : null
        }
      />
      {!submitted ? (
        <div className="empty portfolio-empty">
          <Wallet size={32} />
          <h2>Every position has a source.</h2>
          <p>
            Look up a public account to inspect ordinary spot assets and outcome
            tokens. Your keys stay with you.
          </p>
        </div>
      ) : query.isLoading ? (
        <Loading />
      ) : query.error ? (
        <ErrorState retry={() => query.refetch()} />
      ) : (
        <>
          {query.data && (
            <PortfolioRisk
              key={network + ":" + submitted}
              network={network}
              owner={submitted}
              holdings={query.data.data}
              markets={metadata.data?.data ?? []}
              observedAt={query.data.observedAt}
              fixture={query.data.mode === "fixture"}
              busy={query.isFetching}
              refresh={() => {
                query.refetch();
                metadata.refetch();
              }}
            />
          )}
          <h2>Native balances</h2>
          <div className="category-tabs">
            {["All assets", "Outcomes", "Spot"].map((f) => (
              <button
                key={f}
                className={filter === f ? "selected" : ""}
                onClick={() => setFilter(f)}
              >
                {f}
              </button>
            ))}
          </div>
          {query.data && <Provenance {...query.data} />}
          <div
            className="table-scroll portfolio-table"
            tabIndex={0}
            role="region"
            aria-label="Account balances"
          >
            <table>
              <thead>
                <tr>
                  <th>Asset</th>
                  <th>Total balance</th>
                  <th>Reported hold</th>
                  <th>Unheld balance</th>
                  <th>Entry notional</th>
                  <th>Outcome</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((b, i) => (
                  <tr key={`${b.coin}-${i}`}>
                    <td>
                      <span className="asset-symbol">
                        {b.outcome ? "◇" : "$"}
                      </span>
                      {b.coin}
                      <small>
                        {b.outcome
                          ? "Outcome token"
                          : `Spot token ${b.token === undefined ? "index absent" : b.token === null ? "index null" : b.token}`}
                      </small>
                    </td>
                    <td>{b.total}</td>
                    <td>{b.hold}</td>
                    <td>{available(b) ?? "Unavailable"}</td>
                    <td>{b.entryNotional}</td>
                    <td>
                      {b.outcome ? (
                        <Link
                          data-outcome={outcomeIdentity(
                            outcomeLabel(b.outcome, b.side),
                          )}
                          href={`/markets/${b.outcome}?network=${network}&side=${b.side ?? 0}`}
                        >
                          #{b.outcome} · {outcomeLabel(b.outcome, b.side)}
                          <ArrowUpRight size={12} />
                        </Link>
                      ) : (
                        "—"
                      )}
                      {network === "testnet" &&
                        query.data?.mode === "upstream" &&
                        b.outcome &&
                        b.side && (
                          <BalanceCheck
                            owner={submitted}
                            outcome={b.outcome}
                            side={b.side}
                          />
                        )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {rows.length === 0 && (
            <div className="empty">
              <h3>No balances in this view.</h3>
            </div>
          )}
          <p className="bottom-note">
            Unheld is total less reported hold. Spendability depends on account
            context. Entry notional alone cannot establish cost basis.
          </p>
          <div className="panel">
            <h2>Historical settlement</h2>
            <p>
              Open an outcome to inspect available reports. Reports retain their
              source network and HTTP authentication boundary.
            </p>
            <Link
              className="text-link"
              href={`/markets/62958?network=${network}`}
            >
              Explore a market <ArrowUpRight size={15} />
            </Link>
          </div>
        </>
      )}
    </div>
  );
}

function BalanceCheck({
  owner,
  outcome,
  side,
}: {
  owner: string;
  outcome: string;
  side: string;
}) {
  const q = useQuery({
    queryKey: ["outcome-balance", "testnet", owner, outcome, side],
    enabled: false,
    retry: false,
    queryFn: ({ signal }) =>
      read(
        `/api/balances/${owner}/${outcome}/${side}?network=testnet`,
        z.array(balanceSchema),
        signal,
      ),
  });
  const row = q.data?.data[0];
  return (
    <div>
      <button type="button" disabled={q.isFetching} onClick={() => q.refetch()}>
        Check this balance
      </button>
      {q.isError ? (
        <small>Check unavailable</small>
      ) : (
        q.data && (
          <>
            <small>
              {row
                ? `Separate snapshot · total ${row.total} · held ${row.hold}`
                : "No matching row"}
            </small>
            <Provenance {...q.data} />
          </>
        )
      )}
    </div>
  );
}
