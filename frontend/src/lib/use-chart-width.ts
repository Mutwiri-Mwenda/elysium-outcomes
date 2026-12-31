"use client";
import { useEffect, useRef, useState } from "react";
export function useChartWidth(enabled = true) {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(900);
  useEffect(() => {
    if (!enabled || !ref.current) return;
    const observer = new ResizeObserver((entries) => {
      const next = Math.max(260, Math.floor(entries[0].contentRect.width));
      setWidth((old) => (old === next ? old : next));
    });
    observer.observe(ref.current);
    return () => observer.disconnect();
  }, [enabled]);
  return { ref, width };
}
