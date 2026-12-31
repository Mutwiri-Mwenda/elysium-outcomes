import { Suspense } from "react";
import { Discovery } from "@/components/discovery";
export default function Markets() {
  return (
    <Suspense fallback={<div className="workspace">Loading markets…</div>}>
      <Discovery />
    </Suspense>
  );
}
