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
import { Menu, X, Search } from "lucide-react";
import { read, capabilitySchema } from "@/lib/api";
import { WalletProvider, WalletConnection } from "./wallet";
const NetworkContext = createContext({
  network: "mainnet",
  setNetwork: (_v: string) => {},
});
export const useNetwork = () => useContext(NetworkContext);
export function useCapabilities() {
  const { network } = useNetwork();
  return useQuery({
    queryKey: ["capabilities", network],
    queryFn: async ({ signal }) => {
      const result = await read(
        `/api/capabilities?network=${network}`,
        capabilitySchema,
        signal,
      );
      if (result.network !== network || result.data.network !== network)
        throw new Error("Capability network mismatch");
      return result;
    },
  });
}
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
      <WalletProvider>
        <NetworkContext.Provider value={{ network, setNetwork }}>
          {children}
        </NetworkContext.Provider>
      </WalletProvider>
    </QueryClientProvider>
  );
}
export function Header() {
  const path = usePathname();
  const { network, setNetwork } = useNetwork();
  const [open, setOpen] = useState(false);
  const status = useCapabilities();
  return (
    <>
      <header className="header">
        <Link href="/" className="wordmark" aria-label="Kataret home">
          <span className="brand-symbol" aria-hidden="true">
            k
          </span>
          Kataret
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
          <Link onClick={() => setOpen(false)} href="/markets?view=signals">
            Intelligence
          </Link>
          <Link
            onClick={() => setOpen(false)}
            className={path === "/liquidity" ? "active" : ""}
            href="/liquidity"
          >
            Liquidity
          </Link>
          <Link
            onClick={() => setOpen(false)}
            className={path === "/portfolio" ? "active" : ""}
            href="/portfolio"
          >
            Portfolio
          </Link>
          <Link
            onClick={() => setOpen(false)}
            href="/protocol-status"
            className={path === "/protocol-status" ? "active" : ""}
          >
            Protocol
          </Link>
        </nav>
        <div className="header-right">
          <Link
            href="/markets#market-search"
            aria-label="Find markets"
            className="header-market-search"
            onClick={() => document.getElementById("market-search")?.focus()}
          >
            <Search size={16} />
          </Link>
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
          <WalletConnection />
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
      {path !== "/" && (
        <div className="source-strip">
          <span>
            {path === "/testnet-trading"
              ? "Native testnet review"
              : status.data?.mode === "fixture"
                ? "Historical data"
                : status.data?.mode === "upstream"
                  ? "Market data"
                  : "Loading market data"}
          </span>
          <span>{network}</span>
        </div>
      )}
    </>
  );
}
export function Footer() {
  return (
    <footer>
      <Link href="/" className="wordmark small">
        Kataret.
      </Link>
      <nav className="market-footer-links" aria-label="Footer">
        <Link href="/markets">Markets</Link>
        <Link href="/markets?view=signals">Intelligence</Link>
        <Link href="/liquidity">Liquidity</Link>
        <Link href="/portfolio">Portfolio</Link>
        <Link href="/protocol-status">Protocol</Link>
        <Link href="/#how-it-works">How it works</Link>
        <Link href="/testnet-trading">Testnet trading</Link>
        <a href="https://github.com/Mutwiri-Mwenda/elysium-outcomes">GitHub</a>
      </nav>
    </footer>
  );
}
export function Loading() {
  return (
    <div role="status" className="skeletons">
      <span className="sr-only">Loading observations</span>
      {[1, 2, 3, 4].map((i) => (
        <div aria-hidden="true" className="skeleton" key={i} />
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
  provenance,
}: {
  mode: string;
  network: string;
  observedAt: string | null;
  provenance?: {
    provider: string;
    kind: string;
    sourceTimestamp: string | null;
    snapshot?: { coreHeight: string; epoch: string };
  };
}) {
  return (
    <div className="provenance">
      <span className="dot" />
      {provenance?.provider === "elysium" &&
        `Elysium · sequencer-attested preview · pin ${provenance.snapshot?.coreHeight} · epoch ${provenance.snapshot?.epoch} · `}
      {provenance?.provider === "hyperliquid" ? "Hyperliquid · " : ""}
      {mode === "fixture"
        ? "Historical capture"
        : "Upstream observation"} · {network} ·{" "}
      {mode === "fixture"
        ? "Historical; current freshness unverified"
        : observedAt
          ? `Retrieved ${observedAt}; may be cached`
          : "Retrieval time unavailable"}
      {provenance?.sourceTimestamp
        ? ` · ${provenance.provider === "elysium" ? "Pin time" : "Source timestamp"} ${provenance.sourceTimestamp} ms`
        : ""}
    </div>
  );
}

export function ExecutionAvailability() {
  const query = useCapabilities();
  return (
    <div className="execution-availability" aria-label="Execution availability">
      <p>
        <strong>Trading unavailable</strong>
      </p>
      <p>
        {query.error
          ? "Trading status unavailable. Please try again later."
          : !query.data
            ? "Checking trading availability…"
            : "You can prepare and review an order. Submission is not available yet."}
      </p>
      <Link className="text-link" href="/protocol-status">
        View trading status
      </Link>
    </div>
  );
}
