import { cn } from "@/lib/utils";

// RootKitMark is the simple terminal-prompt mark of the RootKit brand.
export function RootKitMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" aria-hidden="true" className={cn("shrink-0", className)}>
      <rect x="2" y="2" width="28" height="28" rx="8" stroke="currentColor" strokeWidth="2.4" />
      <path
        d="M10 11.5 15.5 16 10 20.5"
        stroke="currentColor"
        strokeWidth="2.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <path d="M17 20.5h5.5" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" />
    </svg>
  );
}

// RootKitBrand is the mark plus the wordmark. The "Kit" part uses the accent color.
export function RootKitBrand({
  className,
  markClassName,
  nameClassName,
}: {
  className?: string;
  markClassName?: string;
  nameClassName?: string;
}) {
  return (
    <span className={cn("inline-flex items-center gap-2", className)}>
      <RootKitMark className={cn("text-primary size-7", markClassName)} />
      <span className={cn("font-semibold tracking-tight", nameClassName)}>
        Root<span className="text-primary">Kit</span>
      </span>
    </span>
  );
}
