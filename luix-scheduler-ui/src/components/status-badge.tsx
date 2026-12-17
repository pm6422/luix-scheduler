import type { ReactNode } from "react";
import { Badge, cn } from "@luixtech/ui";

export type BadgeTone = "emerald" | "amber" | "rose" | "blue" | "neutral";

const TONE_CLASSES: Record<BadgeTone, string> = {
  emerald:
    "bg-emerald-500/10 dark:bg-gradient-to-r dark:from-emerald-950/60 dark:to-emerald-900/40 text-emerald-700 dark:text-emerald-300 border-emerald-500/20 dark:border-emerald-500/30",
  amber:
    "bg-amber-500/10 dark:bg-gradient-to-r dark:from-amber-950/60 dark:to-amber-900/40 text-amber-700 dark:text-amber-300 border-amber-500/20 dark:border-amber-500/30",
  rose:
    "bg-rose-500/10 dark:bg-gradient-to-r dark:from-rose-950/60 dark:to-rose-900/40 text-rose-700 dark:text-rose-300 border-rose-500/20 dark:border-rose-500/30",
  blue:
    "bg-blue-500/10 dark:bg-gradient-to-r dark:from-blue-950/60 dark:to-blue-900/40 text-blue-700 dark:text-blue-300 border-blue-500/20 dark:border-blue-500/30",
  neutral:
    "bg-muted/50 dark:bg-muted/40 text-muted-foreground border-border/50",
};

interface StatusBadgeProps {
  tone?: BadgeTone;
  children: ReactNode;
  className?: string;
}

export function StatusBadge({
  tone = "neutral",
  children,
  className,
}: StatusBadgeProps) {
  return (
    <Badge
      variant="outline"
      className={cn(
        "inline-flex items-center gap-1 h-5 rounded-md border px-1.5 py-0 text-[10px] font-bold uppercase tracking-wider shadow-none shrink-0 leading-none",
        TONE_CLASSES[tone],
        className,
      )}
    >
      {children}
    </Badge>
  );
}
