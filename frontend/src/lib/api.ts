import { z } from "zod";
const decimal = z.string().regex(/^-?\d+(\.\d+)?$/);
export const marketSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  sides: z.array(z.string()).length(2),
  quote: z.string().nullable().optional(),
  groups: z.array(z.string()),
  category: z.string(),
});
export type Market = z.infer<typeof marketSchema>;
export const bookSchema = z
  .object({
    coin: z.string(),
    time: z.string(),
    bids: z.array(
      z.object({ price: decimal, quantity: decimal, orders: z.string() }),
    ),
    asks: z.array(
      z.object({ price: decimal, quantity: decimal, orders: z.string() }),
    ),
    bestBid: decimal.optional(),
    bestAsk: decimal.optional(),
    midpoint: decimal.optional(),
    spread: decimal.optional(),
    relativeSpread: decimal.optional(),
    bidDepth: decimal.optional(),
    bidNotional: decimal.optional(),
  })
  .nullable();
export const balanceSchema = z.object({
  coin: z.string(),
  total: decimal,
  hold: decimal,
  entryNotional: decimal,
  token: z.string().nullable().optional(),
  outcome: z.string().optional(),
  side: z.string().optional(),
});
export const settlementSchema = z
  .object({
    id: z.string(),
    name: z.string(),
    description: z.string(),
    fraction: decimal,
    complement: decimal,
    details: z.string(),
    authentication: z.string(),
  })
  .nullable();
export async function read<T>(
  path: string,
  schema: z.ZodType<T>,
  signal?: AbortSignal,
) {
  const response = await fetch(path, { signal });
  if (!response.ok)
    throw new Error(
      response.status === 502
        ? "This observation is unavailable in the selected source."
        : "The request could not be completed.",
    );
  return z
    .object({
      network: z.enum(["mainnet", "testnet"]),
      mode: z.enum(["fixture", "upstream"]),
      observedAt: z.string().nullable(),
      data: schema,
    })
    .parse(await response.json());
}
export function title(m: Market) {
  const fields = Object.fromEntries(
    m.description.split("|").map((v) => {
      const i = v.indexOf(":");
      return [v.slice(0, i), v.slice(i + 1)];
    }),
  );
  if (m.name === "template:binaryPrice")
    return `${fields.perp || "Asset"} · ${fields.threshold || "price"} threshold`;
  if (fields.participant) return fields.participant;
  return m.name;
}
export const sampleAddress = "0x0334d8effe13d4a3e3b2e0b15b0c458fa69e428a";
