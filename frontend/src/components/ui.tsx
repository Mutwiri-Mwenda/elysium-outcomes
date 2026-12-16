"use client";
import * as Dialog from "@radix-ui/react-dialog";
import * as Tooltip from "@radix-ui/react-tooltip";
import { cva, type VariantProps } from "class-variance-authority";
import { clsx } from "clsx";
import { twMerge } from "tailwind-merge";
import { X, Info } from "lucide-react";
import type { ButtonHTMLAttributes, ReactNode } from "react";
const styles = cva("button", {
  variants: {
    variant: { primary: "primary", secondary: "secondary", ghost: "ghost" },
  },
  defaultVariants: { variant: "primary" },
});
export function Button({
  variant,
  className,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & VariantProps<typeof styles>) {
  return (
    <button
      className={twMerge(clsx(styles({ variant }), className))}
      {...props}
    />
  );
}
export function Help({ children }: { children: ReactNode }) {
  return (
    <Tooltip.Provider>
      <Tooltip.Root>
        <Tooltip.Trigger aria-label="Explain this value" className="help">
          <Info size={14} />
        </Tooltip.Trigger>
        <Tooltip.Portal>
          <Tooltip.Content className="tooltip" sideOffset={8}>
            {children}
            <Tooltip.Arrow />
          </Tooltip.Content>
        </Tooltip.Portal>
      </Tooltip.Root>
    </Tooltip.Provider>
  );
}
export function StatusDialog() {
  return (
    <Dialog.Root>
      <Dialog.Trigger asChild>
        <button className="status-trigger">
          <span className="dot" /> Development status
        </button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="dialog">
          <Dialog.Title>Built with clear boundaries.</Dialog.Title>
          <Dialog.Description>
            Explore Hyperliquid observations through the HIP-4 SDK. Each view
            identifies historical fixtures or upstream reads. Native execution
            through Elysium and direct Hyperliquid remains disabled.
          </Dialog.Description>
          <ul>
            <li>Market discovery and exact book analytics</li>
            <li>Public account balance lookup</li>
            <li>Unauthenticated settlement observations</li>
          </ul>
          <p>Trading, wallet signing and live recent trades are unavailable.</p>
          <Dialog.Close className="dialog-close" aria-label="Close status">
            <X />
          </Dialog.Close>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
