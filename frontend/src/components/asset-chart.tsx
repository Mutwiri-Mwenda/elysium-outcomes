"use client";
import { useEffect, useMemo, useRef, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import {
  createChart,
  AreaSeries,
  CandlestickSeries,
  LineSeries,
  ColorType,
  CrosshairMode,
  LineStyle,
  type UTCTimestamp,
  type ISeriesApi,
  type IChartApi,
} from "lightweight-charts";
import {
  CandlestickChart,
  ChartArea,
  ChartLine,
  Maximize2,
  Minimize2,
  Minus,
  Plus,
  RotateCcw,
} from "lucide-react";
import { readChart, useOHLC, type Asset } from "./pulse-data";
import {
  combine,
  geckoDays,
  intervals,
  money,
  nativeSeconds,
  ranges,
  sourceInterval,
  unsupported,
  type Bar,
  type Feed,
  type Interval,
  type RangeKey,
} from "@/lib/pulse";

const kinds = { Candles: CandlestickChart, Line: ChartLine, Area: ChartArea };
type Kind = keyof typeof kinds;
const steps = Object.keys(intervals) as Interval[];
const windows = Object.keys(ranges) as RangeKey[];
const stamp = (ms: number) =>
  new Date(ms).toISOString().slice(0, 16).replace("T", " ") + " UTC";
const ts = (ms: number) => (ms / 1000) as UTCTimestamp;
const up = "#43d694",
  down = "#ff7478",
  celadon = "#d5f6a0";
type Series =
  ISeriesApi<"Candlestick"> | ISeriesApi<"Line"> | ISeriesApi<"Area">;

function Graph({
  bars,
  kind,
  step,
  target,
  identity,
  symbol,
  spot,
}: {
  bars: Bar[];
  kind: Kind;
  step: number;
  target?: string;
  identity: string;
  symbol: Asset;
  spot?: string;
}) {
  const container = useRef<HTMLDivElement>(null);
  const api = useRef<IChartApi | null>(null);
  const rendered = useRef<{
    id: string;
    kind: Kind;
    series: Series[];
    rows: Bar[];
    spot?: string;
    target?: string;
  } | null>(null);
  const [cursor, setCursor] = useState<number>();
  const hover = bars.find((b) => b.time === cursor) ?? bars.at(-1)!;
  useEffect(() => {
    const chart = createChart(container.current!, {
      autoSize: true,
      layout: {
        background: { type: ColorType.Solid, color: "#171916" },
        textColor: "#bfc4b8",
        fontFamily: "Inter, sans-serif",
        attributionLogo: true,
      },
      grid: {
        vertLines: { color: "#252822" },
        horzLines: { color: "#292c26" },
      },
      crosshair: { mode: CrosshairMode.Normal },
      rightPriceScale: {
        borderVisible: false,
        scaleMargins: { top: 0.1, bottom: 0.12 },
      },
      timeScale: {
        borderVisible: false,
        timeVisible: true,
        secondsVisible: false,
        minBarSpacing: 0.05,
        lockVisibleTimeRangeOnResize: true,
        rightOffset: 2,
      },
      handleScroll: { vertTouchDrag: false },
    });
    api.current = chart;
    chart.subscribeCrosshairMove((e) =>
      setCursor(typeof e.time === "number" ? e.time * 1000 : undefined),
    );
    return () => {
      api.current = null;
      rendered.current = null;
      chart.remove();
    };
  }, []);
  useEffect(() => {
    const chart = api.current!;
    const prev = rendered.current;
    const groups: Bar[][] = [];
    for (const b of bars) {
      const last = groups.at(-1)?.at(-1);
      if (!last || (kind !== "Candles" && b.time !== last.time + step))
        groups.push([]);
      groups.at(-1)!.push(b);
    }
    const point = (b: Bar) =>
      kind === "Candles"
        ? {
            time: ts(b.time),
            open: Number(b.open),
            high: Number(b.high),
            low: Number(b.low),
            close: Number(b.close),
          }
        : { time: ts(b.time), value: Number(b.close) };
    const reset = prev?.id !== identity;
    const rebuild =
      !prev ||
      prev.kind !== kind ||
      prev.series.length !== groups.length ||
      prev.target !== target ||
      prev.spot !== spot;
    const visible = !reset && chart.timeScale().getVisibleLogicalRange();
    if (rebuild && prev) prev.series.forEach((s) => chart.removeSeries(s));
    const series: Series[] = [];
    groups.forEach((rows, i) => {
      const options = {
        lastValueVisible: !spot && i === groups.length - 1,
        priceLineVisible: !spot && i === groups.length - 1,
        priceFormat: { type: "price" as const, precision: 2, minMove: 0.01 },
      };
      const s: Series =
        !rebuild && prev
          ? prev.series[i]
          : kind === "Candles"
            ? chart.addSeries(CandlestickSeries, {
                ...options,
                upColor: up,
                downColor: down,
                wickUpColor: up,
                wickDownColor: down,
                borderVisible: false,
              })
            : kind === "Line"
              ? chart.addSeries(LineSeries, {
                  ...options,
                  color: celadon,
                  lineWidth: 2,
                })
              : chart.addSeries(AreaSeries, {
                  ...options,
                  lineColor: celadon,
                  topColor: "#d5f6a042",
                  bottomColor: "#d5f6a000",
                  lineWidth: 2,
                });
      series.push(s);
      if (rebuild && spot && i === 0)
        s.createPriceLine({
          price: Number(spot),
          color: celadon,
          lineWidth: 1,
          lineStyle: LineStyle.Dotted,
          axisLabelVisible: true,
          title: "Spot",
        });
      if (rebuild && target && i === 0)
        s.createPriceLine({
          price: Number(target),
          color: "#f0cf86",
          lineWidth: 1,
          lineStyle: LineStyle.Dashed,
          axisLabelVisible: true,
          title: "Target",
        });
      if (
        !reset &&
        !rebuild &&
        groups.length === 1 &&
        prev.rows.length === bars.length &&
        bars.every((b, j) =>
          j === bars.length - 1
            ? prev.rows[j].time === b.time
            : prev.rows[j] === b,
        )
      ) {
        s.update(point(rows.at(-1)!));
      } else {
        const data = [];
        for (const [j, b] of rows.entries()) {
          if (j && b.time > rows[j - 1].time + step)
            data.push({ time: ts(rows[j - 1].time + step) });
          data.push(point(b));
        }
        s.setData(data);
      }
    });
    rendered.current = { id: identity, kind, series, rows: bars, target, spot };
    if (reset || (prev && bars[0].time < prev.rows[0].time))
      chart.timeScale().fitContent();
    else if (visible && rebuild)
      chart.timeScale().setVisibleLogicalRange(visible);
  }, [bars, kind, step, identity, target, spot]);
  function zoom(scale: number) {
    const axis = api.current?.timeScale(),
      range = axis?.getVisibleLogicalRange();
    if (!range || !axis) return;
    axis.setVisibleLogicalRange({
      from: range.to - (range.to - range.from) * scale,
      to: range.to,
    });
  }
  return (
    <>
      <div className="pulse-row">
        <div
          className="pulse-readout"
          data-direction={
            Number(hover.close) >= Number(hover.open) ? "up" : "down"
          }
        >
          <time>{stamp(hover.time)}</time>
          {(["open", "high", "low", "close"] as const).map((k) => (
            <span key={k} title={hover[k]}>
              {k[0].toUpperCase()} <b>{money(hover[k])}</b>
            </span>
          ))}
        </div>
        <div className="pulse-icons">
          <button aria-label="Zoom out" onClick={() => zoom(1.4)}>
            <Minus />
          </button>
          <button aria-label="Zoom in" onClick={() => zoom(0.7)}>
            <Plus />
          </button>
          <button
            aria-label="Fit chart"
            onClick={() => api.current?.timeScale().fitContent()}
          >
            <RotateCcw />
          </button>
        </div>
      </div>
      <span
        className="sr-only"
        role="img"
        aria-label={symbol + " historical USD prices"}
        aria-description={
          bars.length +
          " candles from " +
          stamp(bars[0].time) +
          " to " +
          stamp(bars.at(-1)!.time) +
          ". Use Inspect candle for individual OHLC readings."
        }
      />
      <div className="pulse-plot" ref={container} />
      <input
        type="range"
        className="pulse-inspect"
        min={0}
        max={bars.length - 1}
        value={bars.indexOf(hover)}
        aria-label="Inspect candle"
        aria-valuetext={
          stamp(hover.time) +
          " Open " +
          hover.open +
          " High " +
          hover.high +
          " Low " +
          hover.low +
          " Close " +
          hover.close
        }
        onChange={(e) => setCursor(bars[Number(e.target.value)].time)}
      />
    </>
  );
}

export default function AssetChart({
  symbol,
  target,
  now,
  hasSpot,
  spot,
}: {
  symbol: Asset;
  target?: string;
  now: number;
  hasSpot: boolean;
  spot?: string;
}) {
  const [feed, setFeed] = useState<Feed>(
    hasSpot ? "coingecko" : "hyperliquid-perp",
  );
  const [interval, setIntervalKey] = useState<Interval>("4h");
  const [range, setRange] = useState<RangeKey>("7D");
  const [kind, setKind] = useState<Kind>("Candles");
  const panel = useRef<HTMLDivElement>(null);
  const [full, setFull] = useState(false);
  const perpetual = feed === "hyperliquid-perp";
  const native = sourceInterval(interval);
  const step = nativeSeconds(feed, interval) * 1000;
  const width = intervals[interval] * 1000;
  const cg = useOHLC(symbol, geckoDays(interval, range), !perpetual);
  const head = useQuery({
    queryKey: ["perp-head", symbol, native],
    enabled: perpetual,
    queryFn: ({ signal }) =>
      readChart(
        symbol,
        "hyperliquid-perp",
        "perp/" + native + "/0",
        step,
        signal,
      ),
    staleTime: 55000,
    retry: false,
    refetchInterval: 60000,
  });
  const history = useInfiniteQuery({
    queryKey: ["perp", symbol, native],
    enabled: false,
    initialPageParam: 1,
    queryFn: ({ pageParam, signal }) =>
      readChart(
        symbol,
        "hyperliquid-perp",
        "perp/" + native + "/" + pageParam,
        step,
        signal,
      ),
    getNextPageParam: (p, _all, index) =>
      p.bars?.length && index < 4 ? index + 1 : undefined,
    retry: false,
    staleTime: 60000,
    gcTime: 300000,
  });
  const live = useQuery({
    queryKey: ["perp-current", symbol, native],
    enabled: perpetual,
    retry: false,
    refetchInterval: 3000,
    staleTime: 2000,
    queryFn: ({ signal }) =>
      readChart(
        symbol,
        "hyperliquid-perp",
        "perp/" + native + "/live",
        step,
        signal,
      ),
  });
  const connected =
    perpetual &&
    !!live.data?.bars?.length &&
    live.data.bars[0].time + step > now &&
    !live.isError &&
    live.data.state === "fresh" &&
    now - Date.parse(live.data.observedAt!) < 30000;
  const wasConnected = useRef(false);
  const refresh = head.refetch;
  useEffect(() => {
    if (perpetual && wasConnected.current && !connected)
      void refresh({ cancelRefetch: false });
    wasConnected.current = connected;
  }, [connected, perpetual, refresh]);
  const source = perpetual ? head.data : cg.data;
  const bars = useMemo(() => {
    const map = new Map<number, Bar>();
    const pages = perpetual
      ? [head.data, ...(history.data?.pages ?? [])]
      : [cg.data];
    for (const page of pages ?? [])
      for (const b of page?.bars ?? [])
        if (!map.has(b.time)) map.set(b.time, b);
    // A snapshot of an open bucket is never used as a completed source for rollups.
    const current = live.data?.bars?.[0];
    if (perpetual) {
      const observed = Date.parse(head.data?.observedAt ?? "");
      for (const [time] of map)
        if (time + step > observed && time + step <= now) map.delete(time);
      if (
        connected &&
        current &&
        current.time + step > now &&
        (!map.has(current.time) ||
          Date.parse(live.data!.observedAt!) > observed)
      )
        map.set(current.time, current);
    }
    const raw = Array.from(map.values()).sort((a, b) => a.time - b.time);
    return combine(raw, step, width, now).filter(
      (b) => b.time + width > now - ranges[range] * 1000,
    );
  }, [
    history.data,
    head.data,
    cg.data,
    perpetual,
    connected,
    live.data,
    range,
    step,
    width,
    now,
  ]);
  const gaps = bars.filter(
    (b, i) => i && bars[i - 1].time + width !== b.time,
  ).length;
  const partial =
    !!bars.length && bars[0].time > now - ranges[range] * 1000 + width;
  const delayed = !!bars.length && now - bars.at(-1)!.time >= 2 * width + 60000;
  const stale =
    (perpetual ? head.isError : cg.isError) ||
    source?.state === "stale" ||
    delayed ||
    (perpetual &&
      (!source?.observedAt || now - Date.parse(source.observedAt) > 90000));
  const loading = perpetual ? head.isLoading : cg.isLoading;
  useEffect(() => {
    const close = (e: KeyboardEvent) => {
      if (e.key === "Escape") setFull(false);
    };
    if (full) document.addEventListener("keydown", close);
    return () => document.removeEventListener("keydown", close);
  }, [full]);
  function selectFeed(f: Feed) {
    setFeed(f);
    if (unsupported(f, interval, range)) {
      setRange("7D");
      setIntervalKey("4h");
    }
  }
  const effective = gaps > 32 ? "Candles" : kind;
  return (
    <div
      className={"pulse-chart" + (full ? " pulse-full" : "")}
      ref={panel}
      role="region"
      aria-label={symbol + " underlying price chart"}
    >
      <div className="pulse-row pulse-controls">
        <strong>{symbol} / USD</strong>
        <select
          aria-label="Chart source"
          value={feed}
          onChange={(e) => selectFeed(e.target.value as Feed)}
        >
          <option value="coingecko" disabled={!hasSpot}>
            CoinGecko · spot
          </option>
          <option value="hyperliquid-perp">Hyperliquid · perp</option>
        </select>
        <select
          aria-label="Candle interval"
          value={interval}
          onChange={(e) => setIntervalKey(e.target.value as Interval)}
        >
          {steps.map((i) => {
            const reason = unsupported(feed, i, range);
            return (
              <option key={i} value={i} disabled={!!reason}>
                {i}
                {reason ? " · " + reason : ""}
              </option>
            );
          })}
        </select>
        <div className="pulse-icons">
          {Object.entries(kinds).map(([label, Icon]) => (
            <button
              key={label}
              title={label}
              aria-label={label}
              aria-pressed={effective === label}
              disabled={gaps > 32 && label !== "Candles"}
              onClick={() => setKind(label as Kind)}
            >
              <Icon />
            </button>
          ))}
          <button
            aria-label={full ? "Exit fullscreen" : "Fullscreen chart"}
            onClick={() => setFull(!full)}
          >
            {full ? <Minimize2 /> : <Maximize2 />}
          </button>
        </div>
      </div>
      <div className="pulse-ranges" aria-label="Historical range">
        {windows.map((r) => {
          const reason = unsupported(feed, interval, r);
          return (
            <button
              key={r}
              aria-pressed={r === range}
              disabled={!!reason}
              title={reason || r}
              onClick={() => setRange(r)}
            >
              {r}
            </button>
          );
        })}
      </div>
      <details className="pulse-limits">
        <summary>Interval availability</summary>
        {perpetual
          ? "Mainnet perpetual history is limited to the most recent 5,000 source candles. Select a shorter range for minute intervals."
          : "CoinGecko provides 30m candles on the one-day feed and 4h candles through 30 days. Select 1D for 30m, 1h or 6h candles, or choose Hyperliquid for finer intervals."}{" "}
        Seconds and full history are unavailable. Only complete groups roll up
        to longer intervals.
      </details>
      {loading ? (
        <div className="pulse-loading" />
      ) : bars.length ? (
        <div>
          <Graph
            symbol={symbol}
            bars={bars}
            step={width}
            kind={effective}
            identity={[symbol, feed, interval, range].join("/")}
            target={target}
            spot={perpetual ? undefined : spot}
          />
        </div>
      ) : (
        <p className="pulse-empty">
          Price history unavailable for this window.
        </p>
      )}
      <div className="pulse-row pulse-caption">
        <span>
          {perpetual ? "Hyperliquid mainnet perpetual" : "CoinGecko USD"} ·{" "}
          {interval}
          {step !== width ? " from " + step / 60000 + "m bars" : ""} · UTC{" "}
          {!bars.length
            ? "· Unavailable"
            : connected && step === width
              ? "· Live"
              : stale
                ? "· Stale"
                : perpetual
                  ? "· Snapshot"
                  : "· Closed bars"}
          {gaps > 0 ? " · " + gaps + " gaps" : ""}
          {partial ? " · Partial range" : ""}
          {target && <> · Target {money(target)}</>}
          {history.isError && perpetual && " · Earlier bars unavailable"}
        </span>
        {partial && perpetual && (!history.data || history.hasNextPage) && (
          <button
            className="text-link"
            disabled={history.isFetching}
            onClick={() => history.fetchNextPage({ cancelRefetch: false })}
          >
            {history.isFetching ? "Loading…" : "Load earlier bars"}
          </button>
        )}
        <a href="https://www.tradingview.com/">
          TradingView Lightweight Charts™ · Copyright (с) 2025 TradingView, Inc.
        </a>
      </div>
    </div>
  );
}
