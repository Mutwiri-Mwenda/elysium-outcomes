"use client";
import Link from "next/link";
import {
  useCapabilities,
  useNetwork,
  Loading,
  ErrorState,
} from "@/components/shell";
export default function ProtocolStatus() {
  const query = useCapabilities();
  const { network } = useNetwork();
  return (
    <div className="workspace protocol-status">
      <div className="page-heading">
        <div>
          <div className="eyebrow">TRANSPARENCY</div>
          <h1>
            Protocol status<span className="accent">.</span>
          </h1>
          <p>
            Trading availability, data sources and integration details for{" "}
            {network}.
          </p>
        </div>
      </div>
      <section className="panel">
        <h2>Trading and wallet access</h2>
        <p>
          Wallet connection shares a public Ethereum account only. It does not
          authenticate account ownership, authorize an order or grant trading
          permission. Connection alone requests no signature, chain switch,
          approval or transaction.
        </p>
        <p>
          Orders can be prepared and reviewed. Public order submission and
          cancellation remain disabled on both networks. Separate, explicit
          maintainer authorization and a dedicated testnet owner are required
          before any native testnet transaction.
        </p>
        <p>
          The bounded native testnet flow includes the reviewed transport,
          canonical signing, nonce reservation, submission, cancellation and
          durable reconciliation. Its first market uses pinned outcome-specific
          rules from the official client. Funding and explicit testnet
          authorization remain required. Mainnet stays disabled; no builder fee
          is requested.
        </p>
        <Link className="text-link" href="/testnet-trading">
          Review native testnet session ↗
        </Link>
      </section>
      <section className="panel">
        <h2>Data and provider routing</h2>
        <p>
          {query.data?.mode === "fixture"
            ? "This application is using historical captures. Prices, liquidity and balances are not current, and captures are available for selected markets and accounts only."
            : query.data?.mode === "upstream"
              ? "Each observation identifies its source. A sequencer-attested preview can differ from its HyperCore pin."
              : "Source status is unavailable until the capability check completes."}
        </p>
        <p>
          Testnet tries EL1Read first for book snapshots, settlement status and
          individual outcome balances. Incomplete, invalid or stale reads fall
          back to Hyperliquid. Market discovery, account lists, streams and
          mainnet remain direct. EL1Write is disabled.
        </p>
        <p>
          Settlement reports are HTTP observations, not independent
          cryptographic proof. Original market labels and source timestamps
          remain available in market details.
        </p>
      </section>
      {query.data?.data.native && (
        <section className="panel">
          <h2>Elysium verification</h2>
          <p>
            {query.data.data.native.status}. Last observation:{" "}
            {query.data.data.native.observedAt}.
          </p>
          <p>
            Chain {query.data.data.native.chainId} · Block{" "}
            {query.data.data.native.blockNumber}
          </p>
          <p>
            {query.data.data.native.readStatus}.{" "}
            {query.data.data.native.writeStatus}.
          </p>
          <p>Fallback reason: {query.data.data.native.fallbackReason}</p>
          <p>
            {query.data.mode === "fixture"
              ? "Historical fixture"
              : query.data.data.native.preferredReads?.length
                ? "Elysium first · testnet previews with direct fallback"
                : "Hyperliquid direct"}
          </p>
        </section>
      )}
      <section className="panel">
        <h2>Capabilities by operation</h2>
        {query.isLoading ? (
          <Loading />
        ) : query.error ? (
          <ErrorState retry={() => query.refetch()} />
        ) : (
          query.data && (
            <>
              <p>
                Policy {query.data.data.version} · Evidence reviewed{" "}
                {query.data.data.evidenceDate} · {query.data.network}
              </p>
              <div
                className="status-table"
                tabIndex={0}
                role="region"
                aria-label="Protocol capabilities"
              >
                <table>
                  <thead>
                    <tr>
                      <th>Operation</th>
                      <th>Application</th>
                      <th>Elysium</th>
                      <th>Hyperliquid</th>
                    </tr>
                  </thead>
                  <tbody>
                    {query.data.data.operations.map((op) => (
                      <tr key={op.operation}>
                        <th scope="row">{op.operation}</th>
                        <td>
                          {op.enabled
                            ? query.data.mode === "upstream" &&
                              query.data.data.native?.preferredReads?.includes(
                                op.operation,
                              )
                              ? "Elysium preview · Hyperliquid fallback"
                              : `Available · ${op.provider}`
                            : "Disabled"}
                          {op.blocker && <p>{op.blocker}</p>}
                        </td>
                        <td>{op.elysiumStatus}</td>
                        <td>{op.hyperliquidStatus}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )
        )}
      </section>
      <Link className="text-link" href="/markets">
        Back to markets ↗
      </Link>
    </div>
  );
}
