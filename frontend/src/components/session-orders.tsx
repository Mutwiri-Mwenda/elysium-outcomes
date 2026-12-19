"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";
import { decimalSubtract, decimalCompare } from "@/lib/terminal-math";
const amount = z.string().regex(/^\d{1,32}(\.\d{1,18})?$/);
const records = z.object({
  records: z
    .array(
      z.object({
        mode: z.literal("testnet_native"),
        state: z.string(),
        statusTime: z.string().regex(/^\d+$/).optional(),
        filled: amount,
        orderId: z.string().optional(),
        intent: z.object({
          quantity: amount,
          price: amount,
          expiresAt: z.string(),
          binding: z.object({
            provider: z.literal("hyperliquid"),
            network: z.literal("testnet"),
            owner: z.string(),
            outcomeId: z.string(),
            side: z.number(),
            clientOrderId: z.string(),
          }),
        }),
      }),
    )
    .max(100),
});
export function SessionOrders({
  owner,
  network,
  outcome,
  side,
}: {
  owner?: string | null;
  network: string;
  outcome?: string;
  side?: string | number;
}) {
  const enabled = network === "testnet" && !!owner;
  const query = useQuery({
    queryKey: ["session-orders", owner, network],
    enabled,
    retry: false,
    gcTime: 0,
    queryFn: async ({ signal }) => {
      const res = await fetch("/api/testnet/session", {
        signal,
        cache: "no-store",
      });
      if (!res.ok) throw Error("Unavailable");
      return records.parse(await res.json()).records.filter((r) => {
        const b = r.intent.binding;
        return (
          b.owner === owner?.toLowerCase() &&
          decimalCompare(r.filled, r.intent.quantity) <= 0
        );
      });
    },
  });
  if (!enabled) return null;
  const rows = query.data?.filter(
    ({ intent: { binding: b } }) =>
      !outcome || (b.outcomeId === outcome && String(b.side) === String(side)),
  );
  return (
    <details>
      <summary>Local testnet order history</summary>
      <p>
        Last recorded session states only. Exchange fills and average execution
        prices require matched native data.
      </p>
      {query.isError ? (
        <p>Session unavailable.</p>
      ) : query.isLoading ? (
        <p>Checking…</p>
      ) : !rows?.length ? (
        <p>No matching session records.</p>
      ) : (
        rows.map((r) => (
          <div key={r.intent.binding.clientOrderId}>
            <p>
              Outcome {r.intent.binding.outcomeId} · Side{" "}
              {r.intent.binding.side} · {r.state} · Limit {r.intent.price} USDC
            </p>
            <p>Venue status time (Unix ms) {r.statusTime || "unavailable"}</p>
            <p>
              Filled {r.filled} · Unfilled{" "}
              {decimalSubtract(r.intent.quantity, r.filled)} · Authorization
              expires {r.intent.expiresAt}
            </p>
            {["submitting", "unknown", "cancellation_pending"].includes(
              r.state,
            ) && <p role="alert">Final status unknown. Do not resubmit.</p>}
            <Link href="/testnet-trading">
              Review reconciliation and cancellation eligibility
            </Link>
          </div>
        ))
      )}
    </details>
  );
}
