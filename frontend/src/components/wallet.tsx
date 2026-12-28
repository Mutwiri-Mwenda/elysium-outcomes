"use client";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";

import {
  validateTestnetSigning,
  type TestnetPlan,
  type TestnetReview,
  type NativeSignature,
} from "@/lib/testnet";

type Provider = {
  request: (args: { method: string; params?: unknown[] }) => Promise<unknown>;
  on?: (event: string, listener: (value: unknown) => void) => void;
  removeListener?: (event: string, listener: (value: unknown) => void) => void;
};
type Choice = { name: string; provider: Provider };
const address = (value: unknown): string | null =>
  Array.isArray(value) &&
  typeof value[0] === "string" &&
  /^0x[a-fA-F0-9]{40}$/.test(value[0]) &&
  !/^0x0{40}$/i.test(value[0])
    ? value[0].toLowerCase()
    : null;
const WalletContext = createContext<{
  owner: string | null;
  revision: number;
  choices: Choice[];
  pending: boolean;
  error: string;
  connect: (index?: number) => Promise<void>;
  disconnect: () => void;
  signTestnet: (
    plan: TestnetPlan,
    review: TestnetReview,
    network: string,
  ) => Promise<NativeSignature>;
}>({
  owner: null,
  revision: 0,
  choices: [],
  pending: false,
  error: "",
  connect: async () => {},
  disconnect: () => {},
  signTestnet: async () => {
    throw Error("Wallet unavailable");
  },
});
export const useWallet = () => useContext(WalletContext);

// Account access is separate from the explicitly approved native testnet signing path. No transaction, agent or chain-switch RPC exists.
export function WalletProvider({ children }: { children: ReactNode }) {
  const [choices, setChoices] = useState<Choice[]>([]);
  const [owner, setOwner] = useState<string | null>(null);
  const [provider, setProvider] = useState<Provider | null>(null);
  const [revision, setRevision] = useState(0);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const generation = useRef(0);
  const activeProvider = useRef<Provider | null>(null);
  const disconnect = useCallback(() => {
    generation.current++;
    activeProvider.current = null;
    setOwner(null);
    setProvider(null);
    setPending(false);
    setError("");
    setRevision((v) => v + 1);
  }, []);
  useEffect(() => {
    const add = (p: Provider | undefined, name: string) => {
      if (!p || typeof p.request !== "function") return;
      setChoices((old) =>
        old.some((c) => c.provider === p) || old.length >= 16
          ? old
          : [...old, { name: name.slice(0, 64), provider: p }],
      );
    };
    const announce = (event: Event) => {
      const detail = (event as CustomEvent).detail;
      if (detail && typeof detail.info?.name === "string")
        add(detail.provider, detail.info.name);
    };
    window.addEventListener("eip6963:announceProvider", announce);
    window.dispatchEvent(new Event("eip6963:requestProvider"));
    const injected = window as Window & {
      ethereum?: Provider;
      phantom?: { ethereum?: Provider };
    };
    add(injected.phantom?.ethereum, "Phantom (Ethereum)");
    add(injected.ethereum, "Browser wallet");
    return () => {
      generation.current++;
      activeProvider.current = null;
      window.removeEventListener("eip6963:announceProvider", announce);
    };
  }, []);
  useEffect(() => {
    if (!provider) return;
    const accounts = (value: unknown) => {
      if (activeProvider.current !== provider) return;
      const next = address(value);
      if (!next) {
        disconnect();
        return;
      }
      generation.current++;
      setOwner(next);
      setRevision((v) => v + 1);
    };
    // A chain switch invalidates the connection and all order reviews; never infer HyperCore network from an EVM chain.
    const invalidated = () => {
      if (activeProvider.current === provider) disconnect();
    };
    try {
      provider.on?.("accountsChanged", accounts);
      provider.on?.("chainChanged", invalidated);
      provider.on?.("disconnect", invalidated);
    } catch {
      disconnect();
    }
    return () => {
      try {
        provider.removeListener?.("accountsChanged", accounts);
        provider.removeListener?.("chainChanged", invalidated);
        provider.removeListener?.("disconnect", invalidated);
      } catch {
        /* No provider RPC is needed to forget local permission. */
      }
    };
  }, [provider, disconnect]);
  const connect = async (index = 0) => {
    if (pending) return;
    const choice = choices[index];
    if (!choice) {
      setError(
        "Open this app in an Ethereum-compatible wallet browser or install a wallet extension.",
      );
      return;
    }
    const attempt = ++generation.current;
    activeProvider.current = null;
    setPending(true);
    setError("");
    setOwner(null);
    setProvider(null);
    setRevision((v) => v + 1);
    try {
      const result = address(
        await choice.provider.request({ method: "eth_requestAccounts" }),
      );
      if (attempt !== generation.current) return;
      if (!result) throw new Error("invalid-account");
      activeProvider.current = choice.provider;
      setOwner(result);
      setProvider(choice.provider);
      setRevision((v) => v + 1);
    } catch (e) {
      if (attempt !== generation.current) return;
      setError(
        (e as { code?: number })?.code === 4001
          ? "Wallet connection declined."
          : "Could not connect an Ethereum account. Please try again.",
      );
    } finally {
      if (attempt === generation.current) setPending(false);
    }
  };
  const signTestnet = async (
    plan: TestnetPlan,
    review: TestnetReview,
    network: string,
  ): Promise<NativeSignature> => {
    validateTestnetSigning(plan, review, owner, network);
    const active = activeProvider.current,
      epoch = generation.current;
    if (!active || pending)
      throw Error("Connect the proposed Ethereum account first.");
    const accounts = address(await active.request({ method: "eth_accounts" }));
    if (
      accounts !== owner ||
      epoch !== generation.current ||
      active !== activeProvider.current
    )
      throw Error("Wallet account changed; review again.");
    let result: unknown;
    try {
      result = await active.request({
        method: "eth_signTypedData_v4",
        params: [owner, JSON.stringify(review.preview.typedData)],
      });
    } catch {
      throw Error(
        "Phantom could not sign Hyperliquid's canonical Exchange / 1337 domain. No network or signing-method fallback was attempted.",
      );
    }
    const after = address(await active.request({ method: "eth_accounts" }));
    if (
      after !== owner ||
      epoch !== generation.current ||
      active !== activeProvider.current
    )
      throw Error("Wallet account changed; signature discarded.");
    validateTestnetSigning(plan, review, owner, network);
    if (typeof result !== "string" || !/^0x[0-9a-fA-F]{130}$/.test(result))
      throw Error("Invalid wallet signature.");
    let v = parseInt(result.slice(130, 132), 16);
    if (v === 0 || v === 1) v += 27;
    if (v !== 27 && v !== 28)
      throw Error("Unsupported native recovery identifier.");
    return {
      r: result.slice(0, 66).toLowerCase(),
      s: ("0x" + result.slice(66, 130)).toLowerCase(),
      v,
    };
  };
  return (
    <WalletContext.Provider
      value={{
        owner,
        revision,
        choices,
        pending,
        error,
        connect,
        disconnect,
        signTestnet,
      }}
    >
      {children}
    </WalletContext.Provider>
  );
}
export function WalletConnection() {
  const wallet = useWallet();
  const [selected, setSelected] = useState(0);
  return (
    <div className="wallet-connection">
      {!wallet.owner && wallet.choices.length > 1 && (
        <select
          aria-label="Wallet provider"
          value={selected}
          disabled={wallet.pending}
          onChange={(e) => setSelected(Number(e.target.value))}
        >
          {wallet.choices.map((c, i) => (
            <option key={i} value={i}>
              {c.name}
            </option>
          ))}
        </select>
      )}
      {wallet.owner ? (
        <button
          className="button secondary wallet-button"
          title={wallet.owner}
          aria-label={`Disconnect wallet ${wallet.owner}`}
          onClick={wallet.disconnect}
        >
          {wallet.owner.slice(0, 6)}…{wallet.owner.slice(-4)}
        </button>
      ) : (
        <button
          className="button secondary wallet-button"
          onClick={() =>
            wallet.pending ? wallet.disconnect() : void wallet.connect(selected)
          }
        >
          {wallet.pending ? "Cancel connection" : "Connect wallet"}
        </button>
      )}
      {wallet.error && (
        <p className="wallet-error" role="alert">
          {wallet.error}
        </p>
      )}
    </div>
  );
}
