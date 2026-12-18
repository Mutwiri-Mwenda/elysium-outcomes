// Exact draft calculations and native wire serialization only. No nonce, signature or transport.
const decimal = /^(0|[1-9][0-9]{0,127})(\.[0-9]{1,128})?$/;
export function notional(price: string, quantity: string): string | null {
  if (!decimal.test(price) || !decimal.test(quantity)) return null;
  const [pi, pf = ""] = price.split("."),
    [qi, qf = ""] = quantity.split(".");
  const p = BigInt(pi + pf),
    q = BigInt(qi + qf);
  if (p <= 0n || p >= 10n ** BigInt(pf.length) || q <= 0n) return null;
  const scale = pf.length + qf.length;
  const product = (p * q).toString().padStart(scale + 1, "0");
  return scale
    ? `${product.slice(0, -scale)}.${product.slice(-scale)}`.replace(
        /\.?0+$/,
        "",
      )
    : product;
}
export function nativeAsset(outcome: string, side: number): string | null {
  if (!/^(0|[1-9][0-9]{0,19})$/.test(outcome) || (side !== 0 && side !== 1))
    return null;
  const asset = 100000000n + 10n * BigInt(outcome) + BigInt(side);
  return asset <= 18446744073709551615n ? asset.toString() : null;
}
const canonical = (value: string) =>
  value.includes(".") ? value.replace(/0+$/, "").replace(/\.$/, "") : value;
export type NativeDraft = {
  outcome: string;
  side: number;
  direction: string;
  price: string;
  quantity: string;
  tif: string;
  clientOrderId: string;
};
export function nativeOrderJSON(draft: NativeDraft): string | null {
  const asset = nativeAsset(draft.outcome, draft.side);
  if (
    !asset ||
    notional(draft.price, draft.quantity) === null ||
    !["buy", "sell"].includes(draft.direction) ||
    !["Alo", "Ioc", "Gtc"].includes(draft.tif) ||
    !/^0x[0-9a-f]{32}$/.test(draft.clientOrderId)
  )
    return null;
  // Insert only the validated uint64 decimal token directly, preserving values beyond Number.MAX_SAFE_INTEGER.
  return `{"type":"order","orders":[{"a":${asset},"b":${draft.direction === "buy"},"p":${JSON.stringify(canonical(draft.price))},"s":${JSON.stringify(canonical(draft.quantity))},"r":false,"t":{"limit":{"tif":${JSON.stringify(draft.tif)}}},"c":${JSON.stringify(draft.clientOrderId)}}],"grouping":"na"}`;
}
