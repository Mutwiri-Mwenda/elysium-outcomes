"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  createContext,
  useContext,
  useState,
  useEffect,
  useCallback,
  type ReactNode,
} from "react";
import {
  QueryClient,
  QueryClientProvider,
  useQuery,
} from "@tanstack/react-query";
import { Menu, X, ArrowUpRight } from "lucide-react";
import { z } from "zod";
import { read } from "@/lib/api";
import { StatusDialog } from "./ui";
const NetworkContext = createContext({
  network: "mainnet",
  setNetwork: (_v: string) => {},
});
export const useNetwork = () => useContext(NetworkContext);
export function Providers({ children }: { children: ReactNode }) {
  const [query] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: { staleTime: 60000, retry: 1, refetchOnWindowFocus: false },
        },
      }),
  );
  const [network, updateNetwork] = useState("mainnet");
  useEffect(() => {
    const stored = sessionStorage.getItem("elysium-network");
    if (stored === "mainnet" || stored === "testnet") updateNetwork(stored);
  }, []);
  const setNetwork = useCallback((value: string) => {
    if (value !== "mainnet" && value !== "testnet") return;
    sessionStorage.setItem("elysium-network", value);
    updateNetwork(value);
  }, []);
  return (
    <QueryClientProvider client={query}>
      <NetworkContext.Provider value={{ network, setNetwork }}>
        {children}
      </NetworkContext.Provider>
    </QueryClientProvider>
  );
}
export function Header() {
  const path = usePathname();
  const { network, setNetwork } = useNetwork();
  const [open, setOpen] = useState(false);
  const status = useQuery({
    queryKey: ["status", network],
    queryFn: ({ signal }) =>
      read(
        `/api/status?network=${network}`,
        z.object({ execution: z.string() }),
        signal,
      ),
  });
  return (
    <>
      <header className="header">
        <Link href="/" className="wordmark" aria-label="Elysium home">
          <span className="brand-symbol">e</span>elysium
          <span className="wordmark-dot">.</span>
        </Link>
        <nav
          className={open ? "navigation mobile-open" : "navigation"}
          aria-label="Primary"
        >
          <Link
            onClick={() => setOpen(false)}
            className={path.startsWith("/markets") ? "active" : ""}
            href="/markets"
          >
            Markets
          </Link>
          <Link
            onClick={() => setOpen(false)}
            className={path === "/portfolio" ? "active" : ""}
            href="/portfolio"
          >
            Portfolio
          </Link>
          <Link onClick={() => setOpen(false)} href="/#how-it-works">
            How it works <ArrowUpRight size={12} />
          </Link>
        </nav>
        <div className="header-right">
          <label className="network">
            <span className="dot" />
            <select
              aria-label="Source network"
              value={network}
              onChange={(e) => setNetwork(e.target.value)}
            >
              <option value="mainnet">Mainnet</option>
              <option value="testnet">Testnet</option>
            </select>
          </label>
          <button
            className="mobile-toggle"
            aria-label={open ? "Close navigation" : "Open navigation"}
            aria-expanded={open}
            onClick={() => setOpen(!open)}
          >
            {open ? <X /> : <Menu />}
          </button>
        </div>
      </header>
      <div className="source-strip">
        <span>
          {status.data?.mode === "fixture"
            ? "Historical fixture mode"
            : status.data?.mode === "upstream"
              ? "Upstream observations"
              : "Source status pending"}
        </span>
        <span>Hyperliquid source · Elysium in development</span>
      </div>
    </>
  );
}
export function Footer() {
  return (
    <footer>
      <Link href="/" className="wordmark small">
        elysium.
      </Link>
      <p>A clearer view of what comes next.</p>
      <StatusDialog />
      <span className="footer-note">Read-only research experience</span>
    </footer>
  );
}
export function Loading() {
  return (
    <div
      aria-busy="true"
      aria-label="Loading observations"
      className="skeletons"
    >
      {[1, 2, 3, 4].map((i) => (
        <div className="skeleton" key={i} />
      ))}
    </div>
  );
}
export function ErrorState({ retry }: { retry: () => void }) {
  return (
    <div className="empty" role="alert">
      <h3>We couldn’t retrieve this observation.</h3>
      <p>The source may be unavailable, or this capture may be absent.</p>
      <button className="button secondary" onClick={retry}>
        Try again
      </button>
    </div>
  );
}
export function Provenance({
  mode,
  network,
  observedAt,
}: {
  mode: string;
  network: string;
  observedAt: string | null;
}) {
  return (
    <div className="provenance">
      <span className="dot" />
      {mode === "fixture"
        ? "Historical capture"
        : "Upstream observation"} · {network} ·{" "}
      {observedAt ? `Retrieved ${observedAt}` : "Capture time unavailable"}
    </div>
  );
}
