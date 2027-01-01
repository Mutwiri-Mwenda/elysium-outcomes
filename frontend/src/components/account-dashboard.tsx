"use client";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { read } from "@/lib/api";
import { fresh, amountSchema } from "@/lib/portfolio";
import {
  decimalCompare as cmp,
  decimalProduct as mul,
} from "@/lib/terminal-math";
import { useWallet } from "./wallet";
import { Provenance } from "./shell";

const addr = z.string().regex(/^0x[a-fA-F0-9]{40}$/);
const zero = "0x" + "0".repeat(40);
const profileSchema = z.object({
  owner: addr,
  kind: z.literal("profile"),
  role: z.string(),
  abstraction: z.string().optional(),
});
const termsSchema = z.object({
  owner: addr,
  kind: z.literal("terms"),
  fees: z
    .object({
      userSpotAddRate: amountSchema,
      userSpotCrossRate: amountSchema,
      activeReferralDiscount: amountSchema,
    })
    .nullable(),
  referral: z
    .object({
      referredBy: z.object({ referrer: addr }).nullable(),
      unclaimedRewards: amountSchema,
      builderRewards: amountSchema,
    })
    .nullable(),
});
const linkSchema = z.object({
  owner: addr,
  kind: z.literal("link"),
  status: z.enum(["empty", "different", "match"]),
  registry: z.object({
    emitter: addr,
    core: addr,
    keyEpoch: z.number().int().nonnegative(),
    rotation: z.number().int().nonnegative(),
  }),
});
const options = {
  retry: false,
  gcTime: 0,
  staleTime: 0,
  refetchOnWindowFocus: false,
  refetchOnReconnect: false,
} as const;

type Scope = { owner: string; network: string; now: number };
function useDirect<T extends { owner: string }>(
  scope: Scope,
  kind: string,
  schema: z.ZodType<T>,
  enabled: boolean,
) {
  const { owner, network } = scope;
  return useQuery({
    ...options,
    queryKey: ["account", network, owner, kind],
    enabled,
    queryFn: async ({ signal }) => {
      const r = await read(
        "/api/balances/" + owner + "/" + kind + "?network=" + network,
        schema,
        signal,
      );
      if (
        r.data.owner !== owner ||
        r.mode !== "upstream" ||
        r.provenance?.provider !== "hyperliquid" ||
        r.provenance.kind !== "http_observation" ||
        !r.observedAt
      )
        throw Error("Account mismatch");
      return r;
    },
  });
}

export function useAccountProfile(scope: Scope, fixture: boolean) {
  const query = useDirect(scope, "profile", profileSchema, !fixture);
  const info = query.isError ? undefined : query.data;
  const role = info?.data.role;
  const current = fresh(info?.observedAt, scope.now);
  const supported = role === "user" || role === "subAccount";
  return { query, info, role, current, supported };
}

export function AccountDashboard({
  profileState,
  scope,
  balances,
  orders,
  fills,
  fixture,
}: {
  profileState: ReturnType<typeof useAccountProfile>;
  scope: Scope;
  balances: string;
  orders: string;
  fills: string;
  fixture: boolean;
}) {
  const wallet = useWallet();
  const { query: profile, info, role, current, supported } = profileState;
  const label = fixture
    ? "Historical capture"
    : profile.isFetching
      ? "Checking account…"
      : !role
        ? "Role unavailable"
        : role === "missing"
          ? "No native account reported"
          : role === "user"
            ? "Native Hyperliquid account"
            : role === "subAccount"
              ? "Native Hyperliquid subaccount"
              : "Unsupported account type · " + role;
  return (
    <section className="risk-panel continuity" aria-label="Account dashboard">
      <h2>Account dashboard</h2>
      <p>
        <strong>{label}</strong>
        {info && !current && " · Stale role"}
        {supported &&
          " · Balance mode " + (info?.data.abstraction ?? "unavailable")}
      </p>
      <p>
        Hyperliquid · {scope.network} · {scope.owner}
        <br />
        {wallet.owner === scope.owner.toLowerCase()
          ? "Connected wallet address"
          : "Public address"}{" "}
        · Read-only access. No trading permission requested.
      </p>
      {role === "agent" && (
        <p>
          Use the actual owner or subaccount address. Agent balances cannot
          represent that account.
        </p>
      )}
      <p role="status">
        Balances {balances} · Open orders {orders} · Fills {fills}
      </p>
      {!fixture && (
        <>
          <div className="risk-actions">
            <button
              disabled={profile.isFetching}
              onClick={() => profile.refetch()}
            >
              Check role
            </button>
          </div>
          {info && <Provenance {...info} />}
          {supported && current && <Terms scope={scope} />}
          {scope.network === "testnet" ? (
            <Registry
              scope={scope}
              supported={supported && current && !profile.isFetching}
            />
          ) : (
            <p>
              Elysium registry lookup unavailable on mainnet. Linkage
              unverified.
            </p>
          )}
        </>
      )}
    </section>
  );
}

function Terms({ scope }: { scope: Scope }) {
  const q = useDirect(scope, "terms", termsSchema, false);
  const data = q.isError ? undefined : q.data;
  const fees = data?.data.fees;
  const ref = data?.data.referral;
  return (
    <>
      <div className="risk-actions">
        <button disabled={q.isFetching} onClick={() => q.refetch()}>
          Check fees and attribution
        </button>
      </div>
      {q.isError && <p>Fee and referral reports unavailable.</p>}
      {data && (
        <>
          <Provenance {...data} />
          {!fresh(data.observedAt, scope.now) && (
            <p>Stale terms · check again</p>
          )}
          <p>
            {fees ? (
              <>
                Spot maker{" "}
                {cmp(fees.userSpotAddRate, "0") < 0 ? "rebate rate" : "rate"}{" "}
                {mul(fees.userSpotAddRate, "100")}% · Spot taker{" "}
                {mul(fees.userSpotCrossRate, "100")}% · Active referral discount{" "}
                {mul(fees.activeReferralDiscount, "100")}%
              </>
            ) : (
              "Spot rates unavailable"
            )}
          </p>
          <p>
            HIP-4 charges apply on closing or settlement. See reported fill fees
            below. Spot rates alone cannot price an outcome trade.
          </p>
          <p>
            {ref ? (
              <>
                Reported referrer ·{" "}
                {ref.referredBy?.referrer ?? "None reported"}
                <br />
                Unclaimed rewards {ref.unclaimedRewards} USDC · Builder rewards{" "}
                {ref.builderRewards} USDC
              </>
            ) : (
              "Referral report unavailable"
            )}
          </p>
          <p>
            Attribution preview · No referral change or builder attached by
            Kataret. Proposed builder fee 0 bps. Reward eligibility unverified
            on both providers.
          </p>
          <BuilderPreview />
        </>
      )}
    </>
  );
}

function BuilderPreview() {
  const [volume, setVolume] = useState("");
  const [rate, setRate] = useState("");
  const valid =
    amountSchema.safeParse(volume).success &&
    cmp(volume, "0") > 0 &&
    /^(0|[1-9]\d{0,3})$/.test(rate);
  return (
    <details>
      <summary>Hypothetical builder fee</summary>
      <p>
        For illustration only. No builder, rate approval or HIP-4 eligibility is
        assumed.
      </p>
      <div className="risk-actions">
        <input
          aria-label="Hypothetical USDC notional"
          inputMode="decimal"
          placeholder="USDC notional"
          value={volume}
          onChange={(e) => setVolume(e.target.value)}
        />
        <input
          aria-label="Tenths of a basis point"
          inputMode="numeric"
          placeholder="Tenths of a basis point"
          value={rate}
          onChange={(e) => setRate(e.target.value)}
        />
      </div>
      {valid && (
        <output>
          {mul(mul(rate, volume), "0.00001")} USDC before rounding
        </output>
      )}
    </details>
  );
}

function Registry({
  scope: { owner, network, now },
  supported,
}: {
  scope: Scope;
  supported: boolean;
}) {
  const [input, setInput] = useState("");
  const emitter = input.trim().toLowerCase();
  const valid = addr.safeParse(emitter).success && emitter !== zero;
  const q = useQuery({
    ...options,
    enabled: false,
    queryKey: ["registry", network, owner, emitter],
    queryFn: async ({ signal }) => {
      const r = await read(
        "/api/balances/" + owner + "/link?network=testnet&emitter=" + emitter,
        linkSchema,
        signal,
      );
      const { registry, status } = r.data;
      const expected =
        registry.core === zero
          ? "empty"
          : registry.core.toLowerCase() === owner.toLowerCase()
            ? "match"
            : "different";
      if (
        r.data.owner !== owner ||
        registry.emitter !== emitter ||
        status !== expected ||
        r.provenance?.provider !== "elysium"
      )
        throw Error("Invalid registry observation");
      return r;
    },
  });
  const result = q.isError || q.isFetching ? undefined : q.data;
  const link = result?.data;
  const stamp = Number(result?.provenance?.sourceTimestamp);
  const current =
    fresh(result?.observedAt, now) && stamp <= now && now - stamp < 30000;
  return (
    <details>
      <summary>Elysium linkage · testnet</summary>
      <p>
        Check a specific Elysium contract against this Hyperliquid address. A
        registry entry alone proves neither ownership nor agent approval.
      </p>
      <div className="risk-actions">
        <input
          aria-label="Elysium emitter address"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Emitter contract 0x…"
          maxLength={42}
          spellCheck={false}
        />
        <button disabled={!valid || q.isFetching} onClick={() => q.refetch()}>
          Check registry
        </button>
      </div>
      {q.isError && <p>Registry unavailable · linkage unverified</p>}
      {result && link && (
        <>
          <p role="status">
            {!current
              ? "Stale registry observation"
              : link.status === "empty"
                ? "No link reported for this emitter"
                : link.status === "different"
                  ? "Different HyperCore account"
                  : supported
                    ? "Elysium-linked account · registry match only"
                    : "Registry match · native account unverified"}
          </p>
          {link.status !== "empty" && (
            <p>
              {link.registry.core} · Key epoch {link.registry.keyEpoch} ·
              Rotation {link.registry.rotation}
            </p>
          )}
          <Provenance {...result} />
        </>
      )}
    </details>
  );
}
