"use client";
import { SessionOrders } from "@/components/session-orders";
import { outcomeIdentity } from "@/lib/semantics";
import { useEffect, useState } from "react";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { read, balanceSchema } from "@/lib/api";
import {
  decimalCompare,
  decimalProduct,
  decimalSubtract,
  estimateFill,
  riskSize,
  outcomeUnits,
  quantityFromQuote,
  type Book,
} from "@/lib/terminal-math";
import { scenario, available as unheld } from "@/lib/portfolio";
import { useWallet } from "./wallet";
import { notional, nativeAsset, nativeOrderJSON } from "@/lib/native-order";
export function OrderDraft({
  network,
  outcome,
  side,
  label,
  book,
  priceRequest,
  onDirectionChange,
  freshness,
  settlementFraction,
  quoteAsset,
  settled,
  grouped,
}: {
  network: string;
  outcome: string;
  side: number;
  label: string;
  book?: Book;
  priceRequest?: { price: string; revision: number };
  onDirectionChange?: (value: string) => void;
  freshness?: string;
  settlementFraction?: string;
  quoteAsset?: string;
  settled: boolean;
  grouped: boolean;
}) {
  const [direction, setDirection] = useState("buy");
  const [price, setPrice] = useState("");
  const [rawQuantity, setQuantity] = useState("");
  const [amount, setAmount] = useState("");
  const [entryMode, setEntryMode] = useState("shares");
  const quantity =
    entryMode === "quote"
      ? quantityFromQuote(amount, price) || ""
      : rawQuantity;
  const [capital, setCapital] = useState("");
  const [percent, setPercent] = useState("");
  const [fraction, setFraction] = useState(grouped ? "1" : "0.5");
  const size = riskSize(capital, percent, price);
  const payout =
    grouped && !["0", "1"].includes(fraction)
      ? undefined
      : scenario(
          side === 0 ? quantity : "0",
          side === 1 ? quantity : "0",
          fraction,
        );
  const units = outcomeUnits(network, outcome, quantity);
  const [tif, setTif] = useState("Alo");
  const wallet = useWallet();
  const balances = useQuery({
    queryKey: ["draft-balances", network, wallet.owner],
    enabled: !!wallet.owner,
    queryFn: ({ signal }) =>
      read(
        `/api/balances/${wallet.owner}?network=${network}`,
        z.array(balanceSchema),
        signal,
      ),
    staleTime: 15000,
  });
  const [review, setReview] = useState<{
    action: string;
    owner: string | null;
    reference: string;
  } | null>(null);
  useEffect(() => {
    if (priceRequest) {
      setPrice(priceRequest.price);
      setReview(null);
    }
  }, [priceRequest]);
  const estimate = notional(price, quantity);
  let reportedPayout: string | undefined;
  let reportedProfit: string | undefined;
  try {
    if (settlementFraction && quantity) {
      reportedPayout = decimalProduct(quantity, settlementFraction);
      if (estimate && direction === "buy")
        reportedProfit = decimalSubtract(reportedPayout, estimate);
    }
  } catch {}
  const crossing =
    book &&
    estimate &&
    nativeAsset(outcome, side) !== null &&
    book.coin === "#" + (BigInt(outcome) * 10n + BigInt(side))
      ? estimateFill(book, direction, quantity, price)
      : null;
  const fill =
    tif === "Alo" && crossing
      ? {
          ...crossing,
          worstPrice: undefined,
          impactCost: undefined,
          levelsUsed: 0,
          filled: "0",
          unfilled: quantity,
          notional: "0",
          vwap: undefined,
          slippageBps: undefined,
          spreadCost: undefined,
          partial: false,
        }
      : crossing;
  let available: string | undefined;
  let insufficientBalance = false;
  try {
    const coin =
      direction === "buy"
        ? quoteAsset
        : `+${BigInt(outcome) * 10n + BigInt(side)}`;
    const balance = balances.data?.data.find((b) => b.coin === coin);
    if (balance) {
      const value = unheld(balance);
      if (value !== undefined) {
        available = value;
        insufficientBalance =
          !!estimate &&
          decimalCompare(direction === "buy" ? estimate : quantity, value) > 0;
      }
    }
  } catch {}

  const asset = nativeAsset(outcome, side);
  const update = (setter: (value: string) => void, value: string) => {
    setter(value);
    setReview(null);
  };
  const preview = () => {
    if (review) {
      setReview(null);
      return;
    }
    const bytes = crypto.getRandomValues(new Uint8Array(16));
    const reference =
      "0x" + Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
    const action = nativeOrderJSON({
      outcome,
      side,
      direction,
      price,
      quantity,
      tif,
      clientOrderId: reference,
    });
    if (action) setReview({ action, reference, owner: wallet.owner });
  };
  return (
    <div
      className="panel order-draft terminal-draft"
      aria-label="Offline order preparation"
    >
      <h2>Prepare an order</h2>
      <p className="small-note">
        Choose your price and quantity, then review your order.
      </p>
      <p className="small-note">
        {network} · <span data-outcome={outcomeIdentity(label)}>{label}</span>
      </p>
      <label htmlFor="order-direction">Direction</label>
      <select
        id="order-direction"
        value={direction}
        onChange={(e) => {
          update(setDirection, e.target.value);
          onDirectionChange?.(e.target.value);
        }}
      >
        <option value="buy">Buy</option>
        <option value="sell">Sell</option>
      </select>
      <label htmlFor="order-price">Limit price</label>
      <input
        id="order-price"
        inputMode="decimal"
        maxLength={257}
        value={price}
        onChange={(e) => update(setPrice, e.target.value)}
        autoComplete="off"
      />
      <label htmlFor="order-amount">Quote amount</label>
      <input
        id="order-amount"
        inputMode="decimal"
        maxLength={128}
        value={amount}
        onChange={(e) => {
          setEntryMode("quote");
          update(setAmount, e.target.value);
        }}
        placeholder="Optional · derives shares at limit price"
      />
      <div
        className="size-presets"
        role="group"
        aria-label="Order amount presets"
      >
        {["25", "100", "250", "500"].map((value) => (
          <button
            key={value}
            onClick={() => {
              setEntryMode("quote");
              update(setAmount, value);
            }}
          >
            {value}
          </button>
        ))}
      </div>
      <label htmlFor="order-quantity">Exact quantity</label>
      <input
        id="order-quantity"
        inputMode="decimal"
        maxLength={257}
        value={quantity}
        onChange={(e) => {
          setEntryMode("shares");
          update(setQuantity, e.target.value);
        }}
        autoComplete="off"
      />
      <details className="trade-tools">
        <summary>Size & settlement scenarios</summary>
        {direction === "buy" && (
          <>
            <label>
              Capital ({quoteAsset || "quote units"})
              <input
                inputMode="decimal"
                maxLength={36}
                value={capital}
                onChange={(e) => setCapital(e.target.value)}
              />
            </label>
            <label>
              Risk budget (%)
              <input
                inputMode="decimal"
                maxLength={12}
                value={percent}
                onChange={(e) => setPercent(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="text-link"
              disabled={!size}
              onClick={() => {
                if (size) {
                  setEntryMode("shares");
                  update(setQuantity, size.shares);
                  setAmount("");
                }
              }}
            >
              {size
                ? "Use " + size.shares + " whole shares"
                : "Enter a limit and budget for at least one share"}
            </button>
            <p>
              Maximum loss budget before fees · {size?.budget ?? "Unavailable"}
            </p>
          </>
        )}
        <label>
          Side 0 payout fraction{grouped && " (question outcome · 0 or 1 only)"}
          <input
            inputMode="decimal"
            maxLength={34}
            value={fraction}
            onChange={(e) => setFraction(e.target.value)}
          />
        </label>
        <p>
          Hypothetical settlement for the full quantity ·{" "}
          {payout ??
            (grouped
              ? "Enter a positive quantity and 0 or 1"
              : "Enter a positive quantity and a fraction from 0 to 1")}
        </p>
        {payout && estimate && (
          <p>
            {direction === "buy"
              ? "Payout less limit cost"
              : "Limit proceeds less forgone payout"}{" "}
            ·{" "}
            {direction === "buy"
              ? decimalSubtract(payout, estimate)
              : decimalSubtract(estimate, payout)}{" "}
            {quoteAsset || "quote units"} before fees
          </p>
        )}
        {network === "testnet" && !settled && (
          <p>
            EL1Write alpha · offline split / merge preview.{" "}
            {units
              ? "Outcome " +
                outcome +
                " · split creates " +
                quantity +
                " shares per side, merge consumes the same pair. Action 17 amount " +
                units +
                " (10⁸ units per share). Eligibility and collateral unverified."
              : "Enter whole shares within the uint64 scaled range."}
          </p>
        )}
      </details>
      <label htmlFor="order-tif">Time in force</label>
      <select
        id="order-tif"
        value={tif}
        onChange={(e) => update(setTif, e.target.value)}
      >
        <option value="Alo">Post only (ALO)</option>
        <option value="Ioc">Immediate or cancel (IOC)</option>
        <option value="Gtc">Good til cancelled (GTC)</option>
      </select>
      <p className="small-note" role="status">
        Estimated quote notional:{" "}
        <b data-testid="draft-notional">
          {estimate ?? "Enter a price between 0 and 1 and a positive quantity"}
        </b>
        . Excludes fees; does not establish spendability.
      </p>
      <dl className="draft-estimates">
        {[
          ["Estimated filled shares", fill?.filled],
          ["Estimated unfilled shares", fill?.unfilled],
          ["Estimated VWAP", fill?.vwap],
          ["Levels consumed", fill?.levelsUsed],
          ["Worst touched price", fill?.worstPrice],
          ["Depth impact vs best quote", fill?.impactCost],
          [
            "Spread cost vs midpoint",
            fill?.spreadCost === undefined
              ? undefined
              : fill.spreadCost + " " + (quoteAsset || "quote units"),
          ],
          [
            "Estimated slippage vs best price",
            fill?.slippageBps === undefined
              ? undefined
              : fill.slippageBps + " bps",
          ],
          [
            direction === "buy" ? "Displayed cost" : "Displayed proceeds",
            fill?.notional,
          ],
          ["Fees", "Unknown · excluded"],
          [
            direction === "buy"
              ? "Potential reported settlement payout"
              : "Settlement value of sold shares",
            reportedPayout
              ? `${reportedPayout} · HTTP-reported fraction`
              : "Depends on resolution fraction",
          ],
          [
            "Reported payout less limit cost",
            reportedProfit ? `${reportedProfit} · excludes fees` : undefined,
          ],
          [
            "Maximum quote commitment",
            direction === "buy"
              ? (estimate ?? undefined)
              : "Held shares; balance not verified",
          ],
          [
            "Reported available after holds",
            available ?? "Not verified for this draft",
          ],
          ["Data freshness", freshness || "Snapshot"],
          ["Source timestamp", book?.time],
          ["Execution provider", "Hyperliquid"],
        ].map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value ?? "Unavailable"}</dd>
          </div>
        ))}
      </dl>
      {tif === "Alo" && crossing && (
        <p className="small-note">
          Post-only: no immediate fill is assumed.
          {crossing.filled !== "0"
            ? " This price would cross the observed book and may be rejected."
            : ""}
        </p>
      )}
      {settled && (
        <p role="alert">
          Settlement observed. This market is closed for drafts.
        </p>
      )}
      {price && quantity && !estimate && (
        <p role="alert">
          Use positive plain decimals and a limit strictly between zero and one.
        </p>
      )}
      {tif === "Ioc" && fill?.partial && (
        <p>IOC cancels the unmatched remainder.</p>
      )}
      {insufficientBalance && (
        <p role="alert" className="small-note">
          Draft exceeds the reported available balance. Fees are excluded.
        </p>
      )}
      {fill?.partial && (
        <p role="status" className="small-note">
          Insufficient displayed liquidity at this limit · {fill.unfilled}{" "}
          shares would remain unfilled.
        </p>
      )}
      <SessionOrders
        network={network}
        owner={wallet.owner}
        outcome={outcome}
        side={side}
      />
      <p className="small-note">Draft only. Trading unavailable.</p>
      <button
        className="button secondary"
        disabled={
          estimate === null || asset === null || insufficientBalance || settled
        }
        onClick={preview}
      >
        Preview authorization
      </button>
      {review && estimate !== null && !settled && !insufficientBalance && (
        <div aria-label="Authorization preview" className="small-note">
          <p>Order review · no signature or order will be sent</p>
          <dl>
            <div>
              <dt>Provider / network</dt>
              <dd>Hyperliquid / {network}</dd>
            </div>
            <div>
              <dt>Native asset / side</dt>
              <dd>
                {asset} / {side} ({label})
              </dd>
            </div>
            <div>
              <dt>Order</dt>
              <dd>
                {direction} {quantity} at {price} · {tif}
              </dd>
            </div>
            <div>
              <dt>Selected account</dt>
              <dd>
                {review.owner || "Connect a wallet to select your account"}
              </dd>
            </div>
            <div>
              <dt>Order reference</dt>
              <dd>{review.reference}</dd>
            </div>
            <div>
              <dt>Market constraints</dt>
              <dd>
                Precision and minimums require verified execution validation;
                this export is non-executable.
              </dd>
            </div>
            <div>
              <dt>Fees</dt>
              <dd>
                Fees are unknown; estimated notional excludes fees. No
                application fee is requested.
              </dd>
            </div>
          </dl>
        </div>
      )}
      {review && (
        <button
          className="button secondary"
          onClick={() => {
            const contents = JSON.stringify(
              {
                version: 1,
                provider: "hyperliquid",
                network,
                owner: review.owner,
                executable: false,
                nativeActionJSON: review.action,
              },
              null,
              2,
            );
            const url = URL.createObjectURL(
              new Blob([contents], { type: "application/json" }),
            );
            const link = document.createElement("a");
            link.href = url;
            link.download = `order-draft-${review.reference}.json`;
            link.click();
            setTimeout(() => URL.revokeObjectURL(url), 1000);
          }}
        >
          Save draft
        </button>
      )}
      <button className="button primary" type="button" disabled>
        Trading unavailable
      </button>
      <p className="small-note">
        <Link href="/protocol-status">
          Trading availability and protocol status
        </Link>
      </p>
    </div>
  );
}
