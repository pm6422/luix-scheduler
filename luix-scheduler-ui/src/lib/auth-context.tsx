import { createContext, useContext } from "react";
import type { AuthConfig, CurrentUser } from "@luixtech/ui";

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

export function formatDuration(ms?: number | null): string {
  if (ms === null || ms === undefined) return "-";
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)} s`;
  const m = Math.floor(ms / 60_000);
  const s = ((ms % 60_000) / 1000).toFixed(1);
  return `${m}m ${s}s`;
}
