export const intervals = {
  "1s": 1,
  "5s": 5,
  "10s": 10,
  "15s": 15,
  "30s": 30,
  "1m": 60,
  "5m": 300,
  "10m": 600,
  "15m": 900,
  "30m": 1800,
  "1h": 3600,
  "4h": 14400,
  "6h": 21600,
  "12h": 43200,
  "1D": 86400,
};
export const ranges = {
  "1H": 3600,
  "6H": 21600,
  "12H": 43200,
  "1D": 86400,
  "7D": 604800,
  "15D": 1296000,
  "30D": 2592000,
  "90D": 7776000,
  "1Y": 31536000,
  ALL: Infinity,
};
export type Interval = keyof typeof intervals;
export type RangeKey = keyof typeof ranges;
export type Feed = "coingecko" | "hyperliquid-perp";
export type Bar = {
  time: number;
  open: string;
  high: string;
  low: string;
  close: string;
};

export function sourceInterval(i: Interval) {
  return i === "10m" ? "5m" : i === "6h" ? "1h" : i === "1D" ? "1d" : i;
}
const shortFeed = (i: Interval) => i === "30m" || i === "1h" || i === "6h";
export function unsupported(feed: Feed, i: Interval, r: RangeKey) {
  if (intervals[i] < 60) return "No verified seconds history";
  if (r === "ALL") return "Complete history unavailable";
  if (ranges[r] < intervals[i]) return "Range shorter than one candle";
  if (feed === "coingecko") {
    if (!shortFeed(i) && i !== "4h" && i !== "12h" && i !== "1D")
      return "Demo supports 30m and 4h source candles";
    if (shortFeed(i) && ranges[r] > 86400) return "30m feed limited to one day";
    if (ranges[r] > ranges["30D"])
      return "Longer Demo windows use four-day candles";
  } else if (ranges[r] / (intervals[i] / factor(i)) > 4950)
    return "Exceeds the perpetual history window";
  return "";
}
export const factor = (i: Interval) => (i === "10m" ? 2 : i === "6h" ? 6 : 1);
export function geckoDays(i: Interval, r: RangeKey) {
  return shortFeed(i) ? 1 : ranges[r] <= ranges["7D"] ? 7 : 30;
}
export function nativeSeconds(feed: Feed, i: Interval) {
  return feed === "coingecko"
    ? shortFeed(i)
      ? 1800
      : 14400
    : intervals[i] / factor(i);
}

// Compare positive canonical fixed-point prices without conversion to binary floats.
function greater(a: string, b: string) {
  const [x, f = ""] = a.split("."),
    [y, g = ""] = b.split(".");
  if (x.length !== y.length) return x.length > y.length;
  if (x !== y) return x > y;
  return f.padEnd(g.length, "0") > g.padEnd(f.length, "0");
}
export function combine(bars: Bar[], step: number, width: number, now: number) {
  if (step === width) return bars;
  if (width < step || width % step !== 0) throw Error("Nonintegral interval");
  const out: Bar[] = [];
  const size = width / step;
  for (let i = 0; i + size <= bars.length; i++) {
    const first = bars[i];
    if (first.time % width !== 0 || first.time + width > now) continue;
    let high = first.high,
      low = first.low,
      j = 0;
    for (; j < size; j++) {
      const v = bars[i + j];
      if (v.time !== first.time + j * step) break;
      if (greater(v.high, high)) high = v.high;
      if (greater(low, v.low)) low = v.low;
    }
    if (j === size)
      out.push({ ...first, high, low, close: bars[i + size - 1].close });
  }
  return out;
}

export function compact(value?: string, unit = true, places = 2) {
  if (!value) return "—";
  const [whole, frac = ""] = value.replace(/^-/, "").split(".");
  const suffix = ["", "K", "M", "B", "T"];
  let level = unit ? Math.min(4, Math.floor((whole.length - 1) / 3)) : 0;
  const digits = BigInt(whole + frac);
  const round = (n: number) => {
    const divisor = 10n ** BigInt(frac.length + n * 3);
    return (digits * 10n ** BigInt(places) + divisor / 2n) / divisor;
  };
  let scaled = round(level);
  if (unit && level < 4 && scaled >= 1000n * 10n ** BigInt(places))
    scaled = round(++level);
  const str = scaled.toString().padStart(places + 1, "0");
  const head = str.slice(0, -places).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  const tail = str.slice(-places).replace(/0+$/, "");
  return (
    (value.startsWith("-") ? "−" : "") +
    (scaled === 0n && digits !== 0n
      ? "<0." + "0".repeat(places - 1) + "1"
      : head + (tail ? "." + tail : "")) +
    suffix[level]
  );
}
export const money = (s?: string) =>
  s ? "$" + compact(s, false, s.startsWith("0.") ? 6 : 2) : "—";
