import { createContext, useContext } from "react";
import type { AuthConfig, CurrentUser } from "@/lib/api";

export interface AuthContextValue {
  /** Null on the page for guests. */
  user: CurrentUser | null;
  config: AuthConfig;
  refetch: () => void;
  formatTime: (iso?: string | null) => string;
}

export const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth needs an AuthContext");
  return value;
}

export function formatUserTime(
  iso: string | null | undefined,
  timeZoneId?: string | null,
  timeFormatId: "24H" | "12H" | "ISO" = "24H",
): string {
  if (!iso) return "-";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  const tz =
    timeZoneId || Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

  if (timeFormatId === "ISO") {
    return date.toISOString().replace("T", " ").slice(0, 19) + "Z";
  }

  try {
    return new Intl.DateTimeFormat("en-CA", {
      timeZone: tz,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: timeFormatId === "12H",
    })
      .format(date)
      .replace(",", "");
  } catch {
    return date.toLocaleString();
  }
}

export function formatDuration(ms?: number | null): string {
  if (ms === null || ms === undefined) return "-";
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)} s`;
  const m = Math.floor(ms / 60_000);
  const s = ((ms % 60_000) / 1000).toFixed(1);
  return `${m}m ${s}s`;
}
