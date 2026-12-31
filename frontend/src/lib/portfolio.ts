import { z } from "zod";
import {
  decimalCompare as cmp,
  decimalAdd as add,
  decimalProduct as mul,
  decimalSubtract as sub,
  estimateFill,
  bookAnalytics,
  type Book,
} from "./terminal-math.ts";
import type { balanceSchema } from "./api.ts";
export type Holding = z.infer<typeof balanceSchema>;
const amount = z.string().regex(/^-?(0|[1-9]\d{0,35})(\.\d{1,32})?$/);
const id = z.string().regex(/^[1-9]\d{0,19}$/);
export const activitySchema = z.object({
  owner: z.string(),
  kind: z.enum(["orders", "fills"]),
  sourceCount: z.number().int().nonnegative(),
  rows: z.array(
    z.object({
      coin: z.string().regex(/^#(0|[1-9]\d*)[01]$/),
      side: z.enum(["A", "B"]),
      price: amount,
      quantity: amount,
      orderId: id,
      time: id,
      tradeId: id.optional(),
      fee: amount.optional(),
      feeToken: z.string().optional(),
      start: amount.optional(),
      closed: amount.optional(),
    }),
  ),
});
export type EventRow = z.infer<typeof activitySchema>["rows"][number];
export const sum = (xs: string[]) => xs.reduce(add, "0");
export const valid = (x: string) =>
  amount.safeParse(x).success && cmp(x, "0") >= 0;
export function available(b: Holding) {
  if (valid(b.total) && valid(b.hold) && cmp(b.total, b.hold) >= 0)
    return sub(b.total, b.hold);
}
export function fresh(at: string | null | undefined, now: number) {
  const age = now - Date.parse(at ?? "");
  return age >= 0 && age <= 30000;
}
export function valuePosition(b: Holding, book: Book) {
  const free = available(b);
  if (
    free === undefined ||
    book.coin !== "#" + b.coin.slice(1) ||
    !book.coin.startsWith("#") ||
    book.bookState === "crossed"
  )
    return;
  if (
    ![...book.bids, ...book.asks].every(
      (x) =>
        valid(x.price) &&
        cmp(x.price, "1") <= 0 &&
        valid(x.quantity) &&
        cmp(x.quantity, "0") > 0,
    )
  )
    return;
  const { bids, asks, crossed } = bookAnalytics(book);
  if (crossed) return;
  const midpoint =
    bids.length && asks.length
      ? mul(add(bids[0].price, asks[0].price), "0.5")
      : undefined;
  const exit = bids.length ? estimateFill(book, "sell", free) : undefined;
  return {
    midpoint,
    mark: midpoint !== undefined ? mul(midpoint, b.total) : undefined,
    exit,
  };
}
export function scenario(yes: string, no: string, fraction: string) {
  if (![yes, no, fraction].every(valid) || cmp(fraction, "1") > 0) return;
  return add(mul(yes, fraction), mul(no, sub("1", fraction)));
}
export function groups(rows: { key: string; amount: string }[]) {
  const totals = new Map<string, string>();
  for (const { key, amount } of rows)
    totals.set(key, add(totals.get(key) ?? "0", amount));
  return [...totals].sort((a, b) => cmp(b[1], a[1]));
}

// Require a flat anchor, uninterrupted inventory, a matching final balance
// and entry notional, and exact quote-currency fee and sale reconciliation.
export function verifiedPnL(b: Holding, rows: EventRow[], mark?: string) {
  const fills = rows
    .filter((x) => x.coin === "#" + b.coin.slice(1))
    .sort((a, b) => cmp(a.time, b.time));
  if (!fills.length || !valid(b.entryNotional) || available(b) === undefined)
    return;
  let qty = "0",
    basis = "0",
    openFees = "0",
    realized = "0",
    sold = false;
  const seen = new Set<string>();
  for (const [i, x] of fills.entries()) {
    if (
      !x.tradeId ||
      seen.has(x.tradeId) ||
      x.time === fills[i - 1]?.time ||
      x.start === undefined ||
      cmp(x.start, qty) !== 0 ||
      x.closed === undefined ||
      x.feeToken !== "USDC" ||
      x.fee === undefined ||
      cmp(x.quantity, "0") <= 0 ||
      cmp(x.price, "0") < 0 ||
      cmp(x.price, "1") > 0
    )
      return;
    seen.add(x.tradeId);
    const gross = mul(x.quantity, x.price);
    if (x.side === "B") {
      if (cmp(x.closed, "0") !== 0) return;
      qty = add(qty, x.quantity);
      basis = add(basis, gross);
      openFees = add(openFees, x.fee);
    } else {
      // Avoid inferring a lot method or rounding partial fee allocations.
      if (cmp(qty, x.quantity) !== 0 || cmp(sub(gross, basis), x.closed) !== 0)
        return;
      sold = true;
      realized = add(realized, sub(x.closed, add(openFees, x.fee)));
      qty = basis = openFees = "0";
    }
  }
  if (cmp(qty, b.total) !== 0 || cmp(basis, b.entryNotional) !== 0) return;
  return {
    basis,
    realized: sold ? realized : undefined,
    unrealized:
      mark === undefined ? undefined : sub(mark, add(basis, openFees)),
  };
}
