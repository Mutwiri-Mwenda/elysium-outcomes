"use client";
import { useState } from "react";

// Exact local draft arithmetic; never converts financial values to Number.
function notional(price: string, quantity: string): string | null {
  const pattern = /^(0|[1-9][0-9]{0,127})(\.[0-9]{1,128})?$/;
  if (!pattern.test(price) || !pattern.test(quantity)) return null;
  const [pi, pf = ""] = price.split(".");
  const [qi, qf = ""] = quantity.split(".");
  const p = BigInt(pi + pf),
    q = BigInt(qi + qf);
  if (p <= 0n || p >= 10n ** BigInt(pf.length) || q <= 0n) return null;
  const scale = pf.length + qf.length;
  const product = (p * q).toString().padStart(scale + 1, "0");
  if (!scale) return product;
  return `${product.slice(0, -scale)}.${product.slice(-scale)}`.replace(
    /\.?0+$/,
    "",
  );
}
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
  const [preview, setPreview] = useState(false);
  const estimate = notional(price, quantity);
  const asset = /^[0-9]+$/.test(outcome)
    ? (100000000n + 10n * BigInt(outcome) + BigInt(side)).toString()
    : "Unavailable";
  return (
    <div className="panel order-draft" aria-label="Offline order preparation">
      <h2>Prepare an order</h2>
      <p className="small-note">
        Local draft only. Live trading and wallet signatures are disabled. HIP-4
        tick, lot and minimum constraints still need verification.
      </p>
      <p className="small-note">
        Hyperliquid fallback · {network} · {label}
      </p>
      <label htmlFor="order-direction">Direction</label>
      <select
        id="order-direction"
        value={direction}
        onChange={(e) => setDirection(e.target.value)}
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
        onChange={(e) => setPrice(e.target.value)}
        autoComplete="off"
      />
      <label htmlFor="order-quantity">Exact quantity</label>
      <input
        id="order-quantity"
        inputMode="decimal"
        maxLength={257}
        value={quantity}
        onChange={(e) => setQuantity(e.target.value)}
        autoComplete="off"
      />
      <label htmlFor="order-tif">Time in force</label>
      <select
        id="order-tif"
        value={tif}
        onChange={(e) => setTif(e.target.value)}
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
        disabled={estimate === null}
        onClick={() => setPreview(!preview)}
      >
        Preview authorization
      </button>
      {preview && estimate !== null && (
        <div aria-label="Authorization preview" className="small-note">
          <p>Offline preview · no signature requested</p>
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
              <dt>Owner and signer</dt>
              <dd>Same direct native owner wallet; connection disabled</dd>
            </div>
            <div>
              <dt>Authorization</dt>
              <dd>
                Exchange EIP-712 domain; network-bound source; journal-reserved
                nonce; maximum five-minute submission authorization
              </dd>
            </div>
            <div>
              <dt>Fees</dt>
              <dd>
                No builder fee requested; native trading fees require
                verification
              </dd>
            </div>
          </dl>
        </div>
      )}
      <details className="small-note">
        <summary>Execution states (not connected)</summary>
        <dl>
          <div>
            <dt>Pending</dt>
            <dd>
              Submission sent; native acceptance or fills still need
              confirmation.
            </dd>
          </div>
          <div>
            <dt>Unknown</dt>
            <dd>
              Reconcile the original provider. Do not submit another order.
            </dd>
          </div>
          <div>
            <dt>Rejected</dt>
            <dd>Only a definitive native rejection establishes rejection.</dd>
          </div>
          <div>
            <dt>Cancellation pending</dt>
            <dd>
              An acknowledgement does not establish cancellation; a fill may
              race.
            </dd>
          </div>
          <div>
            <dt>Cancelled</dt>
            <dd>Confirmed native cancellation retains earlier fills.</dd>
          </div>
        </dl>
      </details>
    </div>
  );
}
