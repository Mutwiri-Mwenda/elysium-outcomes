"use client";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { read } from "@/lib/api";
const amount = z.string().regex(/^\d{1,128}(\.\d{1,128})?$/);
const activity = z.object({
  coin: z.string(),
  multipleLatestPrices: z.boolean().optional(),
  dayNotional: amount.optional(),
  volumeAt: z.string().datetime().optional(),
  tradesAt: z.string().datetime().optional(),
  trades: z
    .array(
      z.object({
        id: z.string().regex(/^\d+$/),
        time: z.string().regex(/^\d{1,15}$/),
        price: amount,
        quantity: amount,
        side: z.string(),
      }),
    )
    .max(12)
    .optional(),
});
export function useActivity(
  network: string,
  id: string,
  side: number,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ["activity", network, id, side],
    enabled,
    retry: false,
    refetchInterval: 60000,
    queryFn: async ({ signal }) => {
      const r = await read(
        `/api/markets/${id}/activity/${side}?network=${network}`,
        activity,
        signal,
      );
      if (
        r.mode !== "upstream" ||
        r.provenance?.provider !== "hyperliquid" ||
        r.provenance.kind !== "websocket_observation" ||
        r.data.coin !== "#" + (BigInt(id) * 10n + BigInt(side))
      )
        throw Error("Activity identity mismatch");
      return r.data;
    },
  });
}
export function Executions({ data }: { data: z.infer<typeof activity> }) {
  return (
    <section className="panel">
      <h2>Recent executions · {data.coin}</h2>
      <p className="small-note">
        Hyperliquid WebSocket snapshot. Selected side only.{" "}
        {data.volumeAt && (
          <>Volume observed {new Date(data.volumeAt).toUTCString()}. </>
        )}
        {data.tradesAt && (
          <>Trades observed {new Date(data.tradesAt).toUTCString()}.</>
        )}
      </p>
      {data.trades?.length ? (
        <div
          className="table-scroll"
          role="region"
          tabIndex={0}
          aria-label="Recent executed trades"
        >
          <table>
            <thead>
              <tr>
                <th>Trade time (UTC)</th>
                <th>Price</th>
                <th>Shares</th>
                <th>Aggressor</th>
              </tr>
            </thead>
            <tbody>
              {data.trades.map((t) => (
                <tr key={t.time + ":" + t.id}>
                  <td>
                    {new Date(Number(t.time))
                      .toISOString()
                      .replace("T", " ")
                      .slice(0, -1)}
                  </td>
                  <td>{t.price}</td>
                  <td>{t.quantity}</td>
                  <td>
                    {t.side === "B"
                      ? "Buy"
                      : t.side === "A"
                        ? "Sell"
                        : "Unknown"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p>
          {data.trades
            ? "No executions in this snapshot."
            : "Execution data unavailable."}
        </p>
      )}
    </section>
  );
}
