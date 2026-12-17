"use client";
import { useState } from "react";

import Link from "next/link";
import { useWallet } from "./wallet";
import { notional, nativeAsset, nativeOrderJSON } from "@/lib/native-order";
export function OrderDraft({
  network,
  outcome,
  side,
  label,
}: {
  network: string;
  outcome: string;
  side: number;
  label: string;
}) {
  const [direction, setDirection] = useState("buy");
  const [price, setPrice] = useState("");
  const [quantity, setQuantity] = useState("");
  const [tif, setTif] = useState("Alo");
  const wallet = useWallet();
  const [review, setReview] = useState<{
    action: string;
    owner: string | null;
    reference: string;
  } | null>(null);
  const estimate = notional(price, quantity);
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
    <div className="panel order-draft" aria-label="Offline order preparation">
      <h2>Prepare an order</h2>
      <p className="small-note">
        Choose your price and quantity, then review your order.
      </p>
      <p className="small-note">
        {network} · {label}
      </p>
      <label htmlFor="order-direction">Direction</label>
      <select
        id="order-direction"
        value={direction}
        onChange={(e) => update(setDirection, e.target.value)}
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
      <label htmlFor="order-quantity">Exact quantity</label>
      <input
        id="order-quantity"
        inputMode="decimal"
        maxLength={257}
        value={quantity}
        onChange={(e) => update(setQuantity, e.target.value)}
        autoComplete="off"
      />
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
      <button
        className="button secondary"
        disabled={estimate === null || asset === null}
        onClick={preview}
      >
        Preview authorization
      </button>
      {review && estimate !== null && (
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
              <dt>Fees</dt>
              <dd>
                Estimated notional excludes fees. No application fee is
                requested.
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
      <p className="small-note">
        <Link href="/protocol-status">
          Trading availability and protocol status
        </Link>
      </p>
    </div>
  );
}
