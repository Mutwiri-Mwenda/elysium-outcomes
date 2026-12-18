"use client";
import { useEffect, useState } from "react";
import type { Book } from "@/lib/terminal-math";
export function QuoteActivity({ book, mode }: { book?: Book; mode?: string }) {
  const [rows, setRows] = useState<Book[]>([]);
  useEffect(() => {
    if (book)
      setRows((old) =>
        old[0]?.time === book.time ? old : [book, ...old].slice(0, 8),
      );
  }, [book]);
  return (
    <section className="panel quote-activity">
      <div className="panel-heading">
        <h2>Quote activity</h2>
        <span className="eyebrow">NOT EXECUTED TRADES</span>
      </div>
      {rows.length ? (
        <div
          className="table-scroll"
          tabIndex={0}
          role="region"
          aria-label="Quote activity"
        >
          <table>
            <thead>
              <tr>
                <th>Observation</th>
                <th>Bid</th>
                <th>Ask</th>
                <th>Source time</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.time}>
                  <td>
                    {mode === "fixture" ? "Historical quote" : "Quote update"}
                  </td>
                  <td className="bid">{row.bestBid ?? "—"}</td>
                  <td className="ask">{row.bestAsk ?? "—"}</td>
                  <td>{new Date(Number(row.time)).toLocaleTimeString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p className="small-note">No quote observations yet.</p>
      )}
      <p className="small-note">
        Executed trade history and traded volume are unavailable in this data
        path.
      </p>
    </section>
  );
}
