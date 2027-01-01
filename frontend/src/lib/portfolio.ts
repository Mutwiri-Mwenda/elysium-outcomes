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
export const amountSchema = z
  .string()
  .regex(/^-?(0|[1-9]\d{0,35})(\.\d{1,32})?$/);
const id = z.string().regex(/^[1-9]\d{0,19}$/);
export const activitySchema = z.object({
  owner: z.string(),
  kind: z.enum(["orders", "fills", "history"]),
  sourceCount: z.number().int().nonnegative(),
  start: z
    .string()
    .regex(/^(0|[1-9]\d{0,19})$/)
    .optional(),
  end: id.optional(),
  next: id.optional(),
  limited: z.boolean().optional(),
  rows: z.array(
    z.object({
      coin: z.string().regex(/^#(0|[1-9]\d*)[01]$/),
      side: z.enum(["A", "B"]),
      price: amountSchema,
      quantity: amountSchema,
      orderId: id,
      time: id,
      tradeId: id.optional(),
      fee: amountSchema.optional(),
      feeToken: z.string().optional(),
      builderFee: amountSchema.optional(),
      crossed: z.boolean().optional(),
      start: amountSchema.optional(),
      closed: amountSchema.optional(),
    }),
  ),
});
export type EventRow = z.infer<typeof activitySchema>["rows"][number];
export const sum = (xs: string[]) => xs.reduce(add, "0");
export const valid = (x: string) =>
  amountSchema.safeParse(x).success && cmp(x, "0") >= 0;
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

// Aggregate only a reconciled HIP-4 window. Every fill must be represented,
// including round trips whose zero balance may no longer be returned.
export function accountPerformance(
  holdings: Holding[],
  rows: { b: Holding; pnl: ReturnType<typeof verifiedPnL> }[],
  fills: EventRow[],
) {
  if (!fills.length) return;
  const coins = new Set(rows.map(({ b }) => "#" + b.coin.slice(1)));
  if (
    coins.size !== rows.length ||
    holdings.some(
      (b) =>
        b.coin.startsWith("+") &&
        (!valid(b.total) ||
          (cmp(b.total, "0") > 0 && !rows.some((r) => r.b === b))),
    ) ||
    fills.some((f) => !coins.has(f.coin))
  )
    return;
  let realized = "0",
    unrealized = "0";
  for (const { b, pnl } of rows) {
    if (!pnl) return;
    realized = add(realized, pnl.realized ?? "0");
    if (cmp(b.total, "0") > 0) {
      if (pnl.unrealized === undefined) return;
      unrealized = add(unrealized, pnl.unrealized);
    }
  }
  return { realized, unrealized, net: add(realized, unrealized) };
}

export function historyImport() {
  let start = "0",
    end = "",
    count = 0;
  const rows: EventRow[] = [];
  const seen = new Set<string>();
  return {
    rows,
    get count() {
      return count;
    },
    append(page: z.infer<typeof activitySchema>) {
      if (
        page.kind !== "history" ||
        page.start !== start ||
        !page.end ||
        (end && page.end !== end) ||
        page.sourceCount > 2000 ||
        page.rows.length > page.sourceCount ||
        count + page.sourceCount > 10000
      )
        throw Error("Invalid history page");
      end = page.end;
      for (const row of page.rows) {
        const key = row.coin + "/" + row.tradeId;
        if (
          !row.tradeId ||
          seen.has(key) ||
          cmp(row.time, start) < 0 ||
          cmp(row.time, end) > 0 ||
          (page.next && cmp(row.time, page.next) >= 0)
        )
          throw Error("Ambiguous fill");
        seen.add(key);
        rows.push(row);
      }
      count += page.sourceCount;
      if (!page.next) return "";
      if (
        page.limited ||
        !page.sourceCount ||
        count >= 10000 ||
        cmp(page.next, start) <= 0 ||
        cmp(page.next, end) > 0
      )
        throw Error("Invalid history cursor");
      start = page.next;
      return (
        "&start=" + start + "&end=" + end + "&remaining=" + (10000 - count)
      );
    },
  };
}
