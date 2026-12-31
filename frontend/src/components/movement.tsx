import { movementState } from "@/lib/semantics";
export function Movement({
  value,
  text,
  suffix = "",
}: {
  value?: string | null;
  text?: string;
  suffix?: string;
}) {
  const state = movementState(value);
  return (
    <span
      className="financial-movement"
      data-movement={state}
      aria-label={
        state === "unavailable"
          ? "Movement unavailable"
          : `${state} movement ${text ?? value}${suffix}`
      }
    >
      {state === "unavailable" ? (
        "Unavailable"
      ) : (
        <>
          {state === "positive" ? "+" : ""}
          {text ?? value}
          {suffix}
        </>
      )}
    </span>
  );
}
