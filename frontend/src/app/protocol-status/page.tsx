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
          permission. No signature, chain switch, approval or transaction is
          requested.
        </p>
        <p>
          Orders can be prepared and reviewed. Public order submission and
          cancellation remain disabled on both networks. Separate, explicit
          maintainer authorization and a dedicated testnet owner are required
          before any native testnet transaction.
        </p>
        <p>
          Native order serialization, signature recovery and durable
          reconciliation are implemented and tested offline. Venue-specific
          executable constraints, live transport admission and the authorized
          testnet lifecycle must be verified before enabling financial
          execution. No builder fee is requested.
        </p>
      </section>
      <section className="panel">
        <h2>Data and provider routing</h2>
        <p>
          {query.data?.mode === "fixture"
            ? "This application is using historical captures. Prices, liquidity and balances are not current, and captures are available for selected markets and accounts only."
            : query.data?.mode === "upstream"
              ? "Market information comes from Hyperliquid HTTP reads. Retrieval times may reflect cached observations; data can change between observations."
              : "Source status is unavailable until the capability check completes."}
        </p>
        <p>
          Elysium is preferred where the required operation is verified. Current
          market reads use Hyperliquid because the required Elysium outcome
          interfaces are not verified. An unavailable Elysium operation never
          authorizes a financial fallback automatically.
        </p>
        <p>
          Settlement reports are HTTP observations, not independent
          cryptographic proof. Original market labels and source timestamps
          remain available in market details.
        </p>
      </section>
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
              <div className="status-table">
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
                            ? `Available · ${op.provider}`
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
