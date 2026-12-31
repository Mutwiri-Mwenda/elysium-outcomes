// All financial operations use bounded exact rationals. Conversion to Number is
// permitted only by chart components at their rendering boundary.
export type Level = { price: string; quantity: string; orders: string };
export type Book = {
  coin: string;
  time: string;
  bids: Level[];
  asks: Level[];
  bestBid?: string;
  bestAsk?: string;
  midpoint?: string;
  spread?: string;
  relativeSpread?: string;
  bidDepth?: string;
  bidNotional?: string;
  askDepth?: string;
  askNotional?: string;
  bookState?: string;
};
type Q = { n: bigint; d: bigint };
const zero: Q = { n: 0n, d: 1n };
function parse(text: string): Q {
  if (!/^-?(0|[1-9]\d{0,511})(\.\d{1,512})?$/.test(text))
    throw Error("Invalid exact value");
  const negative = text.startsWith("-");
  const [whole, fraction = ""] = (negative ? text.slice(1) : text).split(".");
  return {
    n: BigInt(whole + fraction) * (negative ? -1n : 1n),
    d: 10n ** BigInt(fraction.length),
  };
}
function normal(a: Q): Q {
  let x = a.n < 0n ? -a.n : a.n,
    y = a.d < 0n ? -a.d : a.d;
  while (y) {
    const r = x % y;
    x = y;
    y = r;
  }
  const g = x || 1n;
  return {
    n: (a.n / g) * (a.d < 0n ? -1n : 1n),
    d: (a.d < 0n ? -a.d : a.d) / g,
  };
}
const add = (a: Q, b: Q): Q =>
  normal({ n: a.n * b.d + b.n * a.d, d: a.d * b.d });
const sub = (a: Q, b: Q): Q =>
  normal({ n: a.n * b.d - b.n * a.d, d: a.d * b.d });
const mul = (a: Q, b: Q): Q => normal({ n: a.n * b.n, d: a.d * b.d });
const div = (a: Q, b: Q): Q => {
  if (b.n === 0n) throw Error("Zero divisor");
  return normal({ n: a.n * b.d, d: a.d * b.n });
};
const compare = (a: Q, b: Q) =>
  a.n * b.d === b.n * a.d ? 0 : a.n * b.d < b.n * a.d ? -1 : 1;
const min = (a: Q, b: Q) => (compare(a, b) <= 0 ? a : b);
const trim = (s: string) =>
  s.includes(".") ? s.replace(/0+$/, "").replace(/\.$/, "") : s;
function exact(a: Q): string {
  let d = a.d;
  let twos = 0,
    fives = 0;
  while (d % 2n === 0n) {
    d /= 2n;
    twos++;
  }
  while (d % 5n === 0n) {
    d /= 5n;
    fives++;
  }
  if (d !== 1n) return rounded(a, 18);
  const scale = Math.max(twos, fives);
  const n = (a.n * 10n ** BigInt(scale)) / a.d;
  const abs = (n < 0n ? -n : n).toString().padStart(scale + 1, "0");
  return trim(
    (n < 0n ? "-" : "") +
      (scale ? abs.slice(0, -scale) + "." + abs.slice(-scale) : abs),
  );
}
function rounded(a: Q, scale = 8, floor = false): string {
  const negative = a.n < 0n;
  const numerator = (negative ? -a.n : a.n) * 10n ** BigInt(scale);
  const denominator = a.d < 0n ? -a.d : a.d;
  let n = numerator / denominator;
  const rest = numerator % denominator;
  if (
    !floor &&
    (rest * 2n > denominator || (rest * 2n === denominator && n % 2n !== 0n))
  )
    n++;
  const digits = n.toString().padStart(scale + 1, "0");
  return trim(
    (negative && n ? "-" : "") +
      (scale ? digits.slice(0, -scale) + "." + digits.slice(-scale) : digits),
  );
}
export function decimalAdd(a: string, b: string) {
  return exact(add(parse(a), parse(b)));
}
export function decimalSubtract(a: string, b: string) {
  return exact(sub(parse(a), parse(b)));
}
export function decimalProduct(a: string, b: string) {
  return exact(mul(parse(a), parse(b)));
}
export function decimalCompare(a: string, b: string) {
  return compare(parse(a), parse(b));
}
export function quantityFromQuote(
  amount: string,
  price: string,
): string | null {
  try {
    const a = parse(amount),
      p = parse(price);
    if (
      compare(a, zero) <= 0 ||
      compare(p, zero) <= 0 ||
      compare(p, parse("1")) >= 0
    )
      return null;
    return rounded(div(a, p), 18, true);
  } catch {
    return null;
  }
}
// A full loss at the buy limit consumes at most the chosen budget, before fees.
export function riskSize(capital: string, percent: string, price: string) {
  try {
    const funds = parse(capital),
      risk = parse(percent);
    if (funds.n <= 0n || risk.n <= 0n || compare(risk, parse("100")) > 0)
      return;
    const budget = exact(div(mul(funds, risk), parse("100")));
    const shares = quantityFromQuote(budget, price)?.split(".")[0];
    if (shares && shares !== "0" && shares.length <= 128)
      return { budget, shares };
  } catch {
    return;
  }
}

// EL1Write alpha action 17. Only the amount and identifiers are previewed.
export function outcomeUnits(network: string, id: string, quantity: string) {
  if (
    network !== "testnet" ||
    !/^[1-9]\d{0,9}$/.test(id) ||
    BigInt(id) > 4294967295n ||
    !/^[1-9]\d{0,11}$/.test(quantity)
  )
    return;
  const units = BigInt(quantity) * 100000000n;
  if (units <= 18446744073709551615n) return units.toString();
}

export function basisPoints(relative?: string): string | undefined {
  try {
    return relative === undefined
      ? undefined
      : exact(mul(parse(relative), parse("10000")));
  } catch {
    return;
  }
}
export function ladder(levels: Level[], direction: "bid" | "ask") {
  let quantity = zero,
    notional = zero;
  return [...levels]
    .sort(
      (a, b) =>
        compare(parse(a.price), parse(b.price)) *
        (direction === "bid" ? -1 : 1),
    )
    .map((level) => {
      const p = parse(level.price),
        q = parse(level.quantity);
      if (compare(q, zero) < 0 || compare(p, zero) < 0)
        throw Error("Invalid book level");
      quantity = add(quantity, q);
      notional = add(notional, mul(p, q));
      return {
        ...level,
        cumulativeQuantity: exact(quantity),
        cumulativeNotional: exact(notional),
      };
    });
}
export function bookAnalytics(book: Book) {
  const bids = ladder(book.bids, "bid"),
    asks = ladder(book.asks, "ask");
  const bid = bids.at(-1)?.cumulativeQuantity || "0",
    ask = asks.at(-1)?.cumulativeQuantity || "0";
  const total = add(parse(bid), parse(ask));
  const largest = [...bids, ...asks].reduce(
    (a, b) => (compare(parse(b.quantity), a) > 0 ? parse(b.quantity) : a),
    zero,
  );
  return {
    bids,
    asks,
    bidQuantity: bid,
    askQuantity: ask,
    bidNotional: bids.at(-1)?.cumulativeNotional || "0",
    askNotional: asks.at(-1)?.cumulativeNotional || "0",
    imbalance: total.n
      ? rounded(mul(div(sub(parse(bid), parse(ask)), total), parse("100")), 4)
      : undefined,
    concentration: total.n
      ? rounded(mul(div(largest, total), parse("100")), 4)
      : undefined,
    crossed:
      bids.length > 0 &&
      asks.length > 0 &&
      decimalCompare(bids[0].price, asks[0].price) > 0,
  };
}
export function estimateFill(
  book: Book,
  direction: string,
  quantity: string,
  limit?: string,
) {
  try {
    const requested = parse(quantity);
    if (compare(requested, zero) <= 0 || !["buy", "sell"].includes(direction))
      return null;
    const analytics = bookAnalytics(book);
    if (
      analytics.crossed ||
      book.bookState === "crossed" ||
      [...analytics.asks, ...analytics.bids].some(
        (level) =>
          decimalCompare(level.price, "1") > 0 ||
          decimalCompare(level.quantity, "0") <= 0,
      )
    )
      return null;
    const levels = direction === "buy" ? analytics.asks : analytics.bids;
    const maximum = limit ? parse(limit) : undefined;
    if (
      maximum &&
      (compare(maximum, zero) <= 0 || compare(maximum, parse("1")) >= 0)
    )
      return null;
    let remaining = requested,
      filled = zero,
      notional = zero;
    let worstPrice: string | undefined;
    let levelsUsed = 0;
    for (const level of levels) {
      const p = parse(level.price);
      if (
        maximum &&
        (direction === "buy"
          ? compare(p, maximum) > 0
          : compare(p, maximum) < 0)
      )
        continue;
      worstPrice = level.price;
      levelsUsed++;
      const taken = min(parse(level.quantity), remaining);
      filled = add(filled, taken);
      notional = add(notional, mul(taken, p));
      remaining = sub(remaining, taken);
      if (remaining.n === 0n) break;
    }
    const average = filled.n ? div(notional, filled) : undefined;
    const best = levels[0] ? parse(levels[0].price) : undefined;
    const spreadCost =
      filled.n && analytics.bids.length && analytics.asks.length
        ? exact(
            mul(
              filled,
              div(
                sub(
                  parse(analytics.asks[0].price),
                  parse(analytics.bids[0].price),
                ),
                parse("2"),
              ),
            ),
          )
        : undefined;
    const slippage =
      average && best?.n
        ? mul(
            div(
              direction === "buy" ? sub(average, best) : sub(best, average),
              best,
            ),
            parse("10000"),
          )
        : undefined;
    return {
      levelsUsed,
      worstPrice,
      impactCost:
        best && filled.n
          ? exact(
              direction === "buy"
                ? sub(notional, mul(filled, best))
                : sub(mul(filled, best), notional),
            )
          : undefined,
      requested: exact(requested),
      filled: exact(filled),
      unfilled: exact(remaining),
      notional: exact(notional),
      vwap: average ? rounded(average, 18) : undefined,
      spreadCost,
      slippageBps: slippage ? rounded(slippage, 4) : undefined,
      partial: remaining.n !== 0n,
      sourceTime: book.time,
    };
  } catch {
    return null;
  }
}

// Product warning threshold in absolute probability points, not a venue rule.
export function midpointWarning(book: Book, live: boolean) {
  if (!book.midpoint || book.bookState !== "two-sided") return undefined;
  if (!live)
    return "Unreliable as a current probability · snapshot or stale quote";
  if (!book.spread || decimalCompare(book.spread, "0") <= 0)
    return "Unreliable midpoint · locked or missing spread";
  if (decimalCompare(book.spread, "0.10") >= 0)
    return "Unreliable midpoint · bid and ask differ by at least 10 percentage points";
  return undefined;
}

// USD context only. Round the percentage once at the display boundary.
export function thresholdMove(spot: string, target: string) {
  const price = parse(spot),
    threshold = parse(target);
  if (price.n <= 0n || threshold.n <= 0n) return undefined;
  const delta = sub(threshold, price);
  const distance = exact({ n: delta.n < 0n ? -delta.n : delta.n, d: delta.d });
  const percent = rounded(div(mul(delta, parse("100")), price), 8);
  return { distance, delta: exact(delta), percent };
}

// Display only. Keep raw amounts for all comparisons and totals.
export function percentOf(part: string, total: string) {
  return rounded(mul(div(parse(part), parse(total)), parse("100")), 2);
}

export function priceAlert(
  book: Book | undefined,
  threshold: string,
  above: boolean,
  live: boolean,
  now: number,
) {
  if (!threshold) return "Alert off";
  if (!/^(0(\.\d{1,32})?|1(\.0{1,32})?)$/.test(threshold))
    return "Enter a price from 0 to 1";
  try {
    if (
      !live ||
      !book?.midpoint ||
      book.bookState !== "two-sided" ||
      !book.bestBid ||
      !book.bestAsk ||
      !/^\d{1,16}$/.test(book.time) ||
      BigInt(book.time) > BigInt(now) ||
      BigInt(now) - BigInt(book.time) > 15000n ||
      decimalCompare(book.bestBid, "0") < 0 ||
      decimalCompare(book.bestAsk, "1") > 0 ||
      decimalCompare(book.bestBid, book.bestAsk) >= 0 ||
      decimalCompare(
        decimalProduct(book.midpoint, "2"),
        decimalAdd(book.bestBid, book.bestAsk),
      ) !== 0
    )
      return "Alert paused";
    const cmp = decimalCompare(book.midpoint, threshold);
    return (above ? cmp >= 0 : cmp <= 0) ? "Threshold reached" : "Monitoring";
  } catch {
    return "Alert paused";
  }
}
