import { Suspense } from "react";
import { Liquidity } from "@/components/discovery";
export default function Page() {
  return (
    <Suspense fallback={<div className="workspace">Loading liquidity…</div>}>
      <Liquidity />
    </Suspense>
  );
}
