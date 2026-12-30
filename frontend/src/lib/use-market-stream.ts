"use client";
import { useEffect, useState } from "react";
import { parseMarketEvent, type MarketEvent } from "./market-stream";

export function useMarketStream(
  network: string,
  outcome: string,
  side: number,
  enabled: boolean,
) {
  const key = `${network}:${outcome}:${side}:${enabled}`;
  const [value, setValue] = useState<{
    key: string;
    event?: MarketEvent;
    state: string;
  }>();
  const [now, setNow] = useState(0);
  useEffect(() => {
    if (!enabled) return;
    let active = true;
    let currentSource: EventSource | undefined;
    let retryTimer: ReturnType<typeof setTimeout> | undefined;
    let attempts = 0;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    const connect = () => {
      const source = new EventSource(
        `/api/markets/${outcome}/book/${side}/stream?network=${network}`,
      );
      currentSource = source;
      source.addEventListener("market", (message) => {
        if (!active || source !== currentSource) return;
        try {
          const event = parseMarketEvent(
            (message as MessageEvent).data,
            network,
            outcome,
            side,
          );
          setValue((old) => {
            // A replay may update connection state, never roll the visible book backwards.
            if (
              old?.key === key &&
              old.event?.data &&
              event.data &&
              BigInt(event.data.time) < BigInt(old.event.data.time)
            )
              return { ...old, state: "stale" };
            return { key, event, state: event.state };
          });
          setNow(Date.now());
          if (event.state === "failed" || event.state === "unavailable") {
            source.close();
            currentSource = undefined;
          }
        } catch {
          source.close();
          currentSource = undefined;
          setValue((old) => ({
            key,
            event: old?.key === key ? old.event : undefined,
            state: "failed",
          }));
        }
      });
      source.onerror = () => {
        if (!active || source !== currentSource) return;
        source.close();
        currentSource = undefined;
        const retry = attempts < 3;
        setValue((old) => ({
          key,
          event: old?.key === key ? old.event : undefined,
          state: retry ? "reconnecting" : "unavailable",
        }));
        if (retry) {
          retryTimer = setTimeout(connect, 1000 * 2 ** attempts);
          attempts++;
        }
      };
    };
    connect();
    return () => {
      active = false;
      currentSource?.close();
      if (retryTimer) clearTimeout(retryTimer);
      clearInterval(timer);
    };
  }, [network, outcome, side, enabled, key]);
  const current = value?.key === key ? value : undefined;
  const age = current?.event?.receivedAt
    ? Math.max(
        0,
        Math.floor((now - Date.parse(current.event.receivedAt)) / 1000),
      )
    : undefined;
  const state =
    current?.state === "live" &&
    (age === undefined ||
      age > 15 ||
      (current?.event?.data &&
        BigInt(now) - BigInt(current.event.data.time) > 15000n))
      ? "stale"
      : current?.state || (enabled ? "connecting" : "historical");
  return { event: current?.event, state, age };
}
