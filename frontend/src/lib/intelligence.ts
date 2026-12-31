import { z } from "zod";
import {
  marketSchema,
  displaySide,
  bookSchema,
  displayMarketTitle,
  type Market,
} from "./api.ts";
import {
  decimalCompare,
  decimalSubtract,
  decimalProduct,
  type Book,
} from "./terminal-math.ts";
export const observationSchema = z.object({
  time: z.string().regex(/^\d+$/),
  receivedAt: z.string(),
  metrics: z.record(z.string(), z.string()),
  book: bookSchema,
});
export const signalSchema = z.object({
  source: z.string(),
  relatedEvidence: z
    .array(
      z.object({
        outcome: z.string(),
        question: z.string(),
        observation: observationSchema,
      }),
    )
    .max(3)
    .optional(),
  id: z.string().regex(/^[a-f0-9]{32}$/),
  network: z.enum(["mainnet", "testnet"]),
  outcome: z.string(),
  side: z.literal("0"),
  market: marketSchema,
  type: z.string(),
  headline: z.string(),
  explanation: z.string(),
  risk: z.string(),
  formula: z.string(),
  createdAt: z.string(),
  evaluateAt: z.string(),
  reference: observationSchema,
  trigger: observationSchema,
  status: z.enum(["active", "resolved", "expired"]),
  evaluation: observationSchema.optional(),
  subsequent: z.array(observationSchema).max(8),
  performance: z.string().optional(),
});
export const rowSchema = z.object({
  market: marketSchema,
  encoding: z.string(),
  side: z.literal("0"),
  network: z.enum(["mainnet", "testnet"]),
  fresh: z.boolean(),
  state: z.string(),
  latest: observationSchema.nullable(),
  history: z.array(observationSchema).max(64),
  movement: z.string().optional(),
});
export const intelligenceSchema = z.object({
  sourceKind: z.string(),
  rows: z.array(rowSchema).max(16),
  signals: z.array(signalSchema).max(96),
  lastScan: z.string(),
  catalogueCount: z.number(),
  selected: z.array(z.string()).nullable(),
  observed: z.number(),
  fresh: z.number(),
  maxTrackedPerNetwork: z.number(),
  concurrentPerNetwork: z.number(),
  sampleSeconds: z.number(),
  rotationSeconds: z.number(),
  historyPoints: z.number(),
  signalLimit: z.number(),
  retentionDays: z.number(),
  persistenceError: z.string(),
  historyError: z.string(),
  scope: z.string(),
  ai: z.string(),
  execution: z.literal("disabled"),
});
export type Intel = z.infer<typeof intelligenceSchema>;
export type Row = z.infer<typeof rowSchema>;
export type Signal = z.infer<typeof signalSchema>;
export async function getIntelligence(
  network: string,
  signal?: AbortSignal,
  signalID?: string,
) {
  const r = await fetch(
    `/api/intelligence?network=${network}${signalID ? "&signal=" + encodeURIComponent(signalID) : ""}`,
    { signal },
  );
  if (!r.ok) throw Error("Market intelligence unavailable");
  const v = z
    .object({
      network: z.string(),
      mode: z.enum(["fixture", "upstream"]),
      data: intelligenceSchema,
    })
    .parse(await r.json());
  if (
    v.network !== network ||
    v.data.rows.some((row) => row.network !== network) ||
    v.data.signals.some(
      (s) => s.network !== network || s.outcome !== s.market.id,
    )
  )
    throw Error("Intelligence network mismatch");
  return v;
}
export const labels: Record<string, string> = {
  "related-discrepancy": "Related pricing discrepancy",
  momentum: "Probability momentum",
  "liquidity-increase": "Liquidity increase",
  "liquidity-withdrawal": "Liquidity withdrawal",
  "spread-compression": "Spread compression",
  "spread-expansion": "Spread expansion",
  imbalance: "Book imbalance",
  concentration: "Concentrated liquidity",
  "high-slippage": "High slippage",
  "quality-change": "Book quality change",
  catalyst: "Upcoming catalyst",
  "quote-activity": "Quote activity",
};
export function marketLink(
  m: Pick<Market, "id">,
  network: string,
  side = 0,
  draft = false,
) {
  return `/markets/${m.id}?network=${network}&side=${side}${draft ? "#trade-ticket" : ""}`;
}
export function marketName(m: Market) {
  const f = Object.fromEntries(
    m.description
      .split("|")
      .filter((p) => p.includes(":"))
      .map((p) => {
        const i = p.indexOf(":");
        return [p.slice(0, i), p.slice(i + 1)];
      }),
  );
  if (
    m.name === "template:sportsContestWinner" &&
    f.participantA &&
    f.participantB
  )
    return `${f.participantA} vs ${f.participantB}`;
  if (m.name === "template:priceTouch" && f.perp && f.target)
    return `${f.perp} · ${f.target} price touch`;
  return displayMarketTitle(m);
}
export function numberText(value?: string, digits = 4) {
  if (value === undefined || value === "") return "—";
  const match = value.match(/^(-?\d+)(?:\.(\d+))?$/);
  if (!match) return value;
  const frac = (match[2] || "").slice(0, digits).replace(/0+$/, "");
  return match[1] + (frac ? "." + frac : "");
}
export function probabilityText(value?: string) {
  return value === undefined || value === ""
    ? "Unavailable"
    : numberText(decimalProduct(value, "100"), 2) + "%";
}
export function age(time?: string, now = Date.now()) {
  if (!time || time.startsWith("0001")) return "Not observed";
  const ms = Date.parse(time);
  return Number.isFinite(ms)
    ? Math.max(0, Math.floor((now - ms) / 1000)) + "s ago"
    : "Unavailable";
}
export function rowUsable(r?: Row) {
  if (!r?.fresh || r.state !== "fresh" || !r.latest) return false;
  const now = Date.now(),
    receipt = Date.parse(r.latest.receivedAt),
    source = Number(r.latest.time);
  return (
    Number.isFinite(receipt) &&
    Number.isSafeInteger(source) &&
    now - receipt <= 15000 &&
    receipt - now <= 2000 &&
    now - source <= 15000 &&
    source - now <= 2000
  );
}
export function metric(r: Row | undefined, key: string) {
  return rowUsable(r) ? r!.latest!.metrics[key] : undefined;
}
export function observedStatus(m: Market, r?: Row) {
  if (m.status === "reported-settled") return "reported-settled";
  return rowUsable(r) ? "observed-active" : "unknown";
}
export function compareOptional(
  a: string | undefined,
  b: string | undefined,
  descending = false,
) {
  if (a === undefined || a === "") return b === undefined || b === "" ? 0 : 1;
  if (b === undefined || b === "") return -1;
  return decimalCompare(a, b) * (descending ? -1 : 1);
}
export function filterMarkets(
  markets: Market[],
  rows: Row[],
  search: string,
  category: string,
  status: string,
  grouped = false,
) {
  const byID = new Map(rows.map((r) => [r.market.id, r]));
  return markets.filter(
    (m) =>
      (category === "All markets" || category === m.category) &&
      (!grouped || m.groups.length > 0) &&
      (status === "all" || status === observedStatus(m, byID.get(m.id))) &&
      `${marketName(m)} ${m.name} ${m.description} ${m.id} ${m.groups.join(" ")}`
        .toLowerCase()
        .includes(search.toLowerCase()),
  );
}
export function sortMarkets(markets: Market[], rows: Row[], sort: string) {
  const byID = new Map(rows.map((r) => [r.market.id, r]));
  return [...markets].sort((a, b) => {
    const ar = byID.get(a.id),
      br = byID.get(b.id);
    if (sort === "name")
      return (
        marketName(a).localeCompare(marketName(b)) || a.id.localeCompare(b.id)
      );
    let av: string | undefined, bv: string | undefined;
    if (sort === "deadline") {
      av = a.catalyst ? String(Date.parse(a.catalyst.time)) : undefined;
      bv = b.catalyst ? String(Date.parse(b.catalyst.time)) : undefined;
    }
    if (sort === "depth") {
      av = a.quote === "USDC" ? metric(ar, "bidNotional") : undefined;
      bv = b.quote === "USDC" ? metric(br, "bidNotional") : undefined;
    }
    if (sort === "midpoint") {
      av = metric(ar, "midpoint");
      bv = metric(br, "midpoint");
    }
    if (sort === "spread") {
      av = metric(ar, "spreadBps");
      bv = metric(br, "spreadBps");
    }
    if (sort === "movement") {
      av = rowUsable(ar) ? ar?.movement : undefined;
      bv = rowUsable(br) ? br?.movement : undefined;
    }
    return (
      compareOptional(
        av,
        bv,
        sort === "depth" || sort === "movement" || sort === "midpoint",
      ) || marketName(a).localeCompare(marketName(b))
    );
  });
}
export function movementPP(current?: string, reference?: string) {
  return current && reference
    ? decimalProduct(decimalSubtract(current, reference), "100")
    : undefined;
}
export function groupMarkets(markets: Market[]) {
  const groups = new Map<
    string,
    { id: string; name: string; markets: Market[] }
  >();
  const singles: Market[] = [];
  for (const m of markets) {
    const q = m.questions[0];
    if (!q) {
      singles.push(m);
      continue;
    }
    const group = groups.get(q.id) || {
      id: q.id,
      name: questionName(q),
      markets: [],
    };
    group.markets.push(m);
    groups.set(q.id, group);
  }
  const multiple = [...groups.values()].filter((g) => g.markets.length > 1);
  singles.push(
    ...[...groups.values()]
      .filter((g) => g.markets.length === 1)
      .map((g) => g.markets[0]),
  );
  return { groups: multiple, singles };
}
export function freshnessOfSignal(s: Signal, rows: Row[]) {
  return rowUsable(rows.find((r) => r.market.id === s.outcome))
    ? "Fresh observed book"
    : "Current book unavailable or stale";
}
export function validBook(r: Row): Book | null {
  return r.latest?.book ?? null;
}

export function questionName(q: { name: string; description: string }) {
  const fields = Object.fromEntries(
    q.description.split("|").map((p) => {
      const i = p.indexOf(":");
      return [p.slice(0, i), p.slice(i + 1)];
    }),
  );
  if (fields.participantA && fields.participantB)
    return fields.participantA + " vs " + fields.participantB;
  if (q.name === "template:sportsTournamentWinner" && fields.competition)
    return fields.competition + (fields.season ? " · " + fields.season : "");
  if (q.name === "template:policyRateDecision" && fields.institution)
    return (
      fields.institution +
      " · " +
      (fields.decisionLabel || "policy rate decision")
    );
  return q.name.startsWith("template:")
    ? q.name.slice(9).replace(/([a-z])([A-Z])/g, "$1 $2")
    : q.name;
}
export function discoverySide(m: Market, side: number) {
  const raw = m.sides[side];
  const match = raw.match(/^template:\{([A-Za-z][A-Za-z0-9]*)\}$/);
  if (match) {
    const part = m.description
      .split("|")
      .find((p) => p.startsWith(match[1] + ":"));
    if (part) return part.slice(part.indexOf(":") + 1);
  }
  return displaySide(m, raw);
}
