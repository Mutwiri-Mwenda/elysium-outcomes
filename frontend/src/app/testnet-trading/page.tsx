"use client";
import { useEffect, useRef, useState } from "react";
import { decimalSubtract } from "@/lib/terminal-math";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useNetwork } from "@/components/shell";
import { useWallet } from "@/components/wallet";
import type {
  NativeSignature,
  TestnetPlan,
  TestnetRecord,
  TestnetReview,
} from "@/lib/testnet";
type Session = {
  plan: TestnetPlan;
  csrfToken: string;
  records: TestnetRecord[];
  mainnetEnabled: boolean;
  rules: {
    tick: string;
    lot: string;
    minimumNotional: string;
    buyFee: string;
    builderFee: string;
  };
};
type Observation = {
  role: string;
  accountMode: string;
  availableUSDC: string;
  bestAsk: string;
  observedAt: string;
  marketVerified: boolean;
  rulesVerified: boolean;
};
export default function TestnetTrading() {
  const { network, setNetwork } = useNetwork(),
    wallet = useWallet();
  const [review, setReview] = useState<TestnetReview | null>(null),
    [record, setRecord] = useState<TestnetRecord | null>(null),
    [snapshot, setSnapshot] = useState<Observation | null>(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [signed, setSigned] = useState(false);
  const signature = useRef<NativeSignature | null>(null),
    operation = useRef(0);
  const query = useQuery<Session>({
    queryKey: ["native-testnet-session"],
    retry: false,
    queryFn: async ({ signal }) => {
      const r = await fetch("/api/testnet/session", {
        signal,
        cache: "no-store",
      });
      if (!r.ok) throw Error("Testnet session unavailable");
      const b = await r.json();
      if (
        b.mainnetEnabled !== false ||
        b.plan.network !== "testnet" ||
        typeof b.csrfToken !== "string"
      )
        throw Error("Invalid testnet policy");
      return b;
    },
  });
  const session = query.data;
  useEffect(() => {
    operation.current++;
    signature.current = null;
    setSigned(false);
    setReview(null);
    setBusy(false);
  }, [wallet.owner, wallet.revision, network]);
  const eligible =
    !!session?.plan.approved &&
    wallet.owner === session.plan.owner &&
    network === "testnet";
  const call = async (path: string, body: object) => {
    if (!session) throw Error("Session unavailable");
    const r = await fetch(`/api/testnet/${path}`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Testnet-Session": session.csrfToken,
      },
      body: JSON.stringify(body),
      cache: "no-store",
    });
    const b = await r.json();
    if (!r.ok) {
      if (b.record?.state) setRecord(b.record);
      throw Error(b.error || "Testnet operation blocked");
    }
    return b;
  };
  const run = async (work: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await work();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Testnet operation failed");
    } finally {
      setBusy(false);
    }
  };
  const check = () =>
    run(async () => {
      const r = await fetch("/api/testnet/preflight", { cache: "no-store" });
      const b = await r.json();
      if (!r.ok) throw Error(b.error || "Preflight unavailable");
      setSnapshot(b);
    });
  const prepare = () =>
    run(async () => {
      const v: TestnetReview = await call("prepare", {});
      setReview(v);
      setRecord(v.record);
      signature.current = null;
      setSigned(false);
    });
  const sign = () =>
    run(async () => {
      if (!session || !review) throw Error("Prepare a fresh review first");
      const epoch = operation.current;
      const result = await wallet.signTestnet(session.plan, review, network);
      if (epoch !== operation.current)
        throw Error("Context changed; signature discarded");
      if (review.preview.purpose === "order") {
        const v: TestnetReview = await call("authorize", {
          id: review.record.intent.binding.clientOrderId,
          signature: result,
        });
        if (epoch !== operation.current)
          throw Error("Context changed; restore the original order");
        setRecord(v.record);
      }
      signature.current = result;
      setSigned(true);
    });
  const submit = (cancel: boolean) =>
    run(async () => {
      if (!record || !signature.current || !eligible)
        throw Error("Fresh scoped authorization required");
      const sig = signature.current;
      signature.current = null;
      setSigned(false);
      const v: TestnetRecord = await call(cancel ? "cancel" : "submit", {
        id: record.intent.binding.clientOrderId,
        signature: sig,
      });
      setRecord(v);
      setReview(null);
    });
  const reconcile = (r: TestnetRecord) =>
    run(async () => {
      const v: TestnetRecord = await call("reconcile", {
        id: r.intent.binding.clientOrderId,
      });
      setRecord(v);
      setReview(null);
      signature.current = null;
      setSigned(false);
    });
  const restore = (r: TestnetRecord) =>
    run(async () => {
      const v: TestnetReview = await call("review", {
        id: r.intent.binding.clientOrderId,
      });
      setRecord(v.record);
      setReview(v);
      signature.current = null;
      setSigned(false);
    });
  return (
    <div className="workspace protocol-status testnet-trading">
      <div className="page-heading">
        <div>
          <div className="eyebrow">BOUNDED NATIVE TESTNET SESSION</div>
          <h1>
            Testnet trading<span className="accent">.</span>
          </h1>
          <p>
            Live Hyperliquid testnet preflight, one bounded order and its
            cancellation. Mainnet execution is disabled.
          </p>
        </div>
      </div>
      {query.error && (
        <p role="alert">
          Native testnet session unavailable. No signing or submission is
          enabled.
        </p>
      )}
      {session && (
        <>
          <section className="panel">
            <h2>First testnet order</h2>
            <dl>
              <dt>Proposed Phantom Ethereum account</dt>
              <dd className="native-order-data">{session.plan.owner}</dd>
              <dt>Market / outcome</dt>
              <dd>
                {session.plan.outcome} · <span data-outcome="no">No</span> ·
                asset 100110741
              </dd>
              <dt>Order</dt>
              <dd>
                Buy {session.plan.quantity} at {session.plan.price} USDC · Post
                only (ALO)
              </dd>
              <dt>Maximum notional</dt>
              <dd>{session.plan.maxNotional} testnet USDC</dd>
              <dt>Rules</dt>
              <dd>
                Tick {session.rules.tick} · whole-share lot {session.rules.lot}{" "}
                · minimum {session.rules.minimumNotional} USDC
              </dd>
              <dt>Expected fees</dt>
              <dd>
                Outcome buy {session.rules.buyFee} · builder{" "}
                {session.rules.builderFee} · no EVM gas
              </dd>
            </dl>
            <p role="status">
              {session.plan.approved
                ? "Scoped testnet approval loaded. Fresh preflight and owner signatures are still required."
                : "Awaiting your explicit testnet approval. Signing and submission are locked."}
            </p>
            {network !== "testnet" && (
              <button
                className="button secondary"
                onClick={() => setNetwork("testnet")}
              >
                Use testnet
              </button>
            )}
            {wallet.owner && wallet.owner !== session.plan.owner && (
              <p>Connect the proposed Phantom Ethereum account to continue.</p>
            )}
            <button
              className="button secondary"
              disabled={busy}
              onClick={check}
            >
              Check testnet account
            </button>
            {snapshot && (
              <div aria-label="Testnet preflight">
                <p>
                  Account: {snapshot.role} · Mode: {snapshot.accountMode}
                </p>
                <p>
                  Available native spot collateral: {snapshot.availableUSDC}{" "}
                  USDC
                </p>
                <p>
                  Best ask: {snapshot.bestAsk || "unavailable"} · Market{" "}
                  {snapshot.marketVerified ? "verified" : "unverified"} · Rule
                  source {snapshot.rulesVerified ? "verified" : "unverified"}
                </p>
                <p>Retrieved {snapshot.observedAt}</p>
              </div>
            )}
            <button
              className="button primary"
              disabled={
                !eligible || busy || !!record || !!session.records.length
              }
              onClick={prepare}
            >
              Prepare bounded testnet order
            </button>
            <p className="small-note">
              Connect wallet shares your account only. Any signature requires a
              separate click after approval. No wallet network switch, agent
              registration or builder approval is used.
            </p>
          </section>
          <section className="panel">
            <h2>Testnet collateral</h2>
            <p>
              The native account needs at least 10 spendable spot USDC; target
              11 testnet USDC. Wallet token balances on Ethereum or Solana do
              not fund this order.
            </p>
            <details>
              <summary>
                Funding instructions — separate approval required
              </summary>
              <ol>
                <li>
                  After funding approval, open the{" "}
                  <a
                    href="https://app.hyperliquid-testnet.xyz/drip"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    official testnet faucet
                  </a>{" "}
                  and connect the proposed Phantom Ethereum account. Its claim
                  offers 1,000 mock USDC.
                </li>
                <li>
                  If the credit appears in Perps, separately approve an internal
                  transfer of 11 USDC from Perps to Spot for the same native
                  owner. No EVM bridge or HYPE gas is required for the order
                  API.
                </li>
                <li>
                  If faucet eligibility fails, stop and arrange testnet-only
                  funding. Do not deposit real mainnet funds to unlock the
                  faucet. Do not register an agent or approve builder fees.
                </li>
                <li>
                  Use Check testnet account again. No order can pass preflight
                  until native spot collateral and account status are ready.
                </li>
              </ol>
            </details>
          </section>
          <section className="panel">
            <h2>Authorization and submission</h2>
            <p>
              Hyperliquid requires the canonical Exchange / 1337 EIP-712 domain
              with testnet source b. Phantom supports EIP-712, but compatibility
              with this domain must be confirmed by the first approved
              signature. A refusal stops the flow; the app never changes the
              domain or falls back to another signing method.
            </p>
            {review && (
              <div aria-label="Native authorization review">
                <p>
                  Purpose: {review.preview.purpose} · Account:{" "}
                  {review.preview.owner}
                </p>
                <p className="native-order-data">
                  Order {review.record.intent.binding.clientOrderId}
                </p>
                <p className="native-order-data">
                  Action hash {review.preview.actionHash}
                </p>
                <p>
                  Nonce {review.preview.nonce} · Expires{" "}
                  {new Date(Number(review.preview.expiresAfter)).toISOString()}
                </p>
                <pre className="native-order-data">
                  {JSON.stringify(review.preview.action, null, 2)}
                </pre>
              </div>
            )}
            <button
              className="button secondary"
              disabled={!eligible || !review || busy || signed}
              onClick={sign}
            >
              Sign{" "}
              {review?.preview.purpose === "cancel" ? "cancellation" : "order"}
            </button>
            <button
              className="button primary"
              disabled={!eligible || !signed || busy}
              onClick={() => submit(review?.preview.purpose === "cancel")}
            >
              {review?.preview.purpose === "cancel"
                ? "Submit cancellation"
                : "Submit signed order"}
            </button>
            <p className="small-note">
              Signatures stay in page memory and are cleared on account/network
              changes. A page reload never submits an order.
            </p>
          </section>
          <section className="panel">
            <h2>Original order and recovery</h2>
            {(record ? [record] : session.records).map((r) => (
              <div key={r.intent.binding.clientOrderId}>
                <p className="native-order-data">
                  {r.intent.binding.clientOrderId}
                </p>
                <p>
                  State: {r.state} · Filled: {r.filled} · Native order:{" "}
                  {r.orderId || "not confirmed"}
                </p>
                <p>
                  Unfilled quantity{" "}
                  {decimalSubtract(r.intent.quantity, r.filled)} · Authorization
                  expires {r.intent.expiresAt}. Average fill price and exchange
                  timestamps unavailable without matched fills.
                </p>
                {["unknown", "submitting", "cancellation_pending"].includes(
                  r.state,
                ) && (
                  <p role="alert">
                    Final status unknown. Do not resubmit. Reconcile with the
                    original provider before taking further action.
                  </p>
                )}
                <p>
                  {r.intent.binding.provider} · {r.intent.binding.network}
                </p>
                {["draft", "awaiting_authorization", "authorized"].includes(
                  r.state,
                ) ? (
                  <button
                    className="button secondary"
                    disabled={!eligible || busy}
                    onClick={() => restore(r)}
                  >
                    Restore original review
                  </button>
                ) : (
                  <button
                    className="button secondary"
                    disabled={
                      busy ||
                      ["filled", "cancelled", "rejected", "expired"].includes(
                        r.state,
                      )
                    }
                    onClick={() => reconcile(r)}
                  >
                    Reconcile original order
                  </button>
                )}
                {["open", "partially_filled"].includes(r.state) &&
                  !r.cancellationAuthorization && (
                    <button
                      className="button secondary"
                      disabled={!eligible || busy}
                      onClick={() => {
                        setRecord(r);
                        void run(async () => {
                          const v: TestnetReview = await call(
                            "prepare-cancel",
                            {
                              id: r.intent.binding.clientOrderId,
                            },
                          );
                          setRecord(v.record);
                          setReview(v);
                          signature.current = null;
                          setSigned(false);
                        });
                      }}
                    >
                      Prepare cancellation
                    </button>
                  )}
              </div>
            ))}
            {!record && !session.records.length && (
              <p>No order has been prepared or submitted.</p>
            )}
            <p>
              Unknown responses stay tied to the original account and client
              order ID. Reconcile them; never submit a replacement. A
              cancellation acknowledgement is pending until native status
              confirms it. Racing fills are retained.
            </p>
          </section>
        </>
      )}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      <p>
        <Link className="text-link" href="/protocol-status">
          Protocol status ↗
        </Link>
      </p>
    </div>
  );
}
