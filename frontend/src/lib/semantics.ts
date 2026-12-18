import { decimalCompare } from "./terminal-math.ts";
export type OutcomeIdentity = "yes" | "no" | "other";
// Only actual literal metadata labels or the existing documented template aliases.
// Position, price and movement never determine identity.
export function outcomeIdentity(label: string): OutcomeIdentity {
  const value = label.trim().toLowerCase();
  return value === "yes" || value === "template:yes"
    ? "yes"
    : value === "no" || value === "template:no"
      ? "no"
      : "other";
}
export function movementState(value?: string | null) {
  if (value === undefined || value === null || value === "")
    return "unavailable";
  try {
    const sign = decimalCompare(value, "0");
    return sign > 0 ? "positive" : sign < 0 ? "negative" : "unchanged";
  } catch {
    return "unavailable";
  }
}
const series = [
  "#60A5FA",
  "#C4B5FD",
  "#FBBF24",
  "#67E8F9",
  "#F9A8D4",
  "#CBD5E1",
];
export function seriesColour(
  label: string,
  identity: string,
  comparison = false,
  avoid?: string,
) {
  const kind = outcomeIdentity(label);
  if (!comparison && kind !== "other")
    return kind === "yes" ? "var(--outcome-yes)" : "var(--outcome-no)";
  let hash = 0;
  for (const c of identity + ":" + label)
    hash = (hash * 31 + c.charCodeAt(0)) >>> 0;
  const index = hash % series.length;
  return series[index] === avoid
    ? series[(index + 1) % series.length]
    : series[index];
}
