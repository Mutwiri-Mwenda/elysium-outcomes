"use client";
import Link from "next/link";
import { useState, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { useWallet } from "./wallet";
import { useNetwork } from "./shell";
import { read, bookSchema, displaySide, title, type Market } from "@/lib/api";
import { marketLink } from "@/lib/intelligence";
import { useMarketStream } from "@/lib/use-market-stream";
import { priceAlert } from "@/lib/terminal-math";

const schema = z
  .array(
    z.object({
      id: z.string().regex(/^[0-9]{1,10}$/),
      side: z.union([z.literal(0), z.literal(1)]),
      threshold: z.string().max(34),
      above: z.boolean(),
    }),
  )
  .max(4);
type Item = z.infer<typeof schema>[number];
type Props = {
  markets: Market[];
  selection?: { id: string; side: number };
  live: boolean;
};
export function Watchlist(props: Props) {
  const { network } = useNetwork(),
    { owner } = useWallet();
  const scope = ["kataret.watch.v1", network, owner ?? "guest"].join(".");
  return <Saved key={scope} scope={scope} network={network} {...props} />;
}
function Saved({
  scope,
  network,
  selection,
  markets,
  live,
}: Props & { scope: string; network: string }) {
  const [items, set] = useState<Item[]>();
  const [error, fail] = useState(false);
  useEffect(() => {
    function load() {
      try {
        set(schema.parse(JSON.parse(localStorage.getItem(scope) ?? "[]")));
        fail(false);
      } catch {
        fail(true);
      }
    }
    load();
    window.addEventListener("storage", load);
    return () => window.removeEventListener("storage", load);
  }, [scope]);
  function save(next: Item[]) {
    try {
      localStorage.setItem(scope, JSON.stringify(schema.parse(next)));
      set(next);
    } catch {
      fail(true);
    }
  }
  if (error) return <span role="status">Local watchlist unavailable</span>;
  if (!items) return null;
  if (selection) {
    const saved = items.find(
      (i) => i.id === selection.id && i.side === selection.side,
    );
    return (
      <>
        <button
          type="button"
          className="text-link"
          disabled={!saved && items.length >= 4}
          onClick={() =>
            save(
              saved
                ? items.filter((i) => i !== saved)
                : [
                    ...items,
                    {
                      id: selection.id,
                      side: selection.side === 1 ? 1 : 0,
                      threshold: "",
                      above: true,
                    },
                  ],
            )
          }
        >
          {saved
            ? "Unwatch side"
            : items.length === 4
              ? "Watchlist full"
              : "Watch side"}
        </button>
        {!!items.length && (
          <Link href={"/markets?network=" + network + "#watchlist"}>
            Compare watchlist
          </Link>
        )}
      </>
    );
  }
  if (!items.length) return null;
  return (
    <section className="trade-tools" id="watchlist" aria-label="Watchlist">
      <h2>Watchlist · {network}</h2>
      <p>
        Local to this browser and account. Midpoint alerts run here only while
        this page is open with a fresh stream. Clear the threshold to turn off.
      </p>
      <div className="watch-grid">
        {items.map((item, index) => (
          <Watch
            key={item.id + "-" + item.side}
            {...{ network, item, live }}
            market={markets.find((m) => m.id === item.id)}
            update={(value) =>
              save(
                items.flatMap((other, i) =>
                  i !== index ? [other] : value ? [value] : [],
                ),
              )
            }
          />
        ))}
      </div>
    </section>
  );
}
function Watch({
  network,
  item,
  live,
  market,
  update,
}: {
  network: string;
  item: Item;
  live: boolean;
  market?: Market;
  update: (value?: Item) => void;
}) {
  const { id, side, threshold, above } = item;
  const enabled = !!market && market.status !== "reported-settled";
  const { event, state } = useMarketStream(network, id, side, live && enabled);
  const historical = useQuery({
    queryKey: ["book", network, id, side],
    enabled: !live && enabled,
    queryFn: ({ signal }) =>
      read(
        "/api/markets/" + id + "/book/" + side + "?network=" + network,
        bookSchema,
        signal,
      ),
  });
  const raw = live
    ? event?.data
    : historical.data?.mode === "fixture"
      ? historical.data.data
      : undefined;
  const book =
    enabled && raw?.coin === "#" + (BigInt(id) * 10n + BigInt(side))
      ? raw
      : undefined;
  const status = priceAlert(
    book,
    threshold,
    above,
    live && state === "live",
    Date.now(),
  );
  return (
    <fieldset>
      <legend>
        {market ? (
          <Link href={marketLink(market, network, side)}>
            {title(market)} · {displaySide(market, market.sides[side])}
          </Link>
        ) : (
          id + " · side " + side
        )}
      </legend>
      <p>
        {!enabled
          ? "Unavailable or settled"
          : live
            ? state
            : "Historical fixture"}{" "}
        · {book?.time ?? "—"} (ms)
      </p>
      <p>
        Bid {book?.bestBid ?? "—"} · Ask {book?.bestAsk ?? "—"} · Spread{" "}
        {book?.spread ?? "—"} · Mid {book?.midpoint ?? "—"}
      </p>
      <label>
        Alert when midpoint
        <select
          value={above ? "above" : "below"}
          onChange={(e) =>
            update({ ...item, above: e.target.value === "above" })
          }
        >
          <option value="above">At or above</option>
          <option value="below">At or below</option>
        </select>
      </label>
      <label>
        Price threshold
        <input
          inputMode="decimal"
          maxLength={34}
          value={threshold}
          onChange={(e) => update({ ...item, threshold: e.target.value })}
        />
      </label>
      <p role="status">{status}</p>
      <button className="text-link" onClick={() => update()}>
        Remove side
      </button>
    </fieldset>
  );
}
