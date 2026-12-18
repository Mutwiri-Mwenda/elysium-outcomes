import { Suspense } from "react";
import { SignalDetail } from "@/components/discovery";
export default function Page() {
  return (
    <Suspense fallback={<div className="workspace">Loading signal…</div>}>
      <SignalDetail />
    </Suspense>
  );
}
