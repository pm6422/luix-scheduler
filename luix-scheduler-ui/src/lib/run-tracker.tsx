import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { logsApi } from "@/lib/api";
import { formatDuration } from "@/lib/auth-context";

export type TrackedRun = {
  runId: string | null;
  jobName: string;
  startedAt: number;
};

interface RunTrackerContextValue {
  trackedRuns: Record<string, TrackedRun>;
  beginRun: (jobId: string, jobName: string) => void;
  attachRun: (jobId: string, runId: string, jobName: string) => void;
  failRun: (jobId: string, errorMessage: string) => void;
}

const RunTrackerContext = createContext<RunTrackerContextValue | null>(null);

export function RunTrackerProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  const [trackedRuns, setTrackedRuns] = useState<Record<string, TrackedRun>>(
    {},
  );
  const timersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(
    new Map(),
  );
  const startedAtRef = useRef<Map<string, number>>(new Map());
  const settledRunsRef = useRef<Set<string>>(new Set());
  const mountedRef = useRef(true);

  const clearTimer = useCallback((jobId: string) => {
    const existing = timersRef.current.get(jobId);
    if (existing !== undefined) {
      clearTimeout(existing);
      timersRef.current.delete(jobId);
    }
  }, []);

  const clearTracked = useCallback(
    (jobId: string) => {
      clearTimer(jobId);
      startedAtRef.current.delete(jobId);
      setTrackedRuns((prev) => {
        if (!(jobId in prev)) return prev;
        const next = { ...prev };
        delete next[jobId];
        return next;
      });
    },
    [clearTimer],
  );

  useEffect(() => {
    mountedRef.current = true;
    const timers = timersRef.current;
    return () => {
      mountedRef.current = false;
      for (const timer of timers.values()) {
        clearTimeout(timer);
      }
      timers.clear();
    };
  }, []);

  const beginRun = useCallback(
    (jobId: string, jobName: string) => {
      clearTimer(jobId);
      const startedAt = Date.now();
      startedAtRef.current.set(jobId, startedAt);
      setTrackedRuns((prev) => ({
        ...prev,
        [jobId]: { runId: null, jobName, startedAt },
      }));
      toast.loading(`Running ${jobName}...`, { id: `run-${jobId}` });
    },
    [clearTimer],
  );

  const failRun = useCallback(
    (jobId: string, errorMessage: string) => {
      clearTracked(jobId);
      toast.error(errorMessage, { id: `run-${jobId}` });
    },
    [clearTracked],
  );

  const attachRun = useCallback(
    (jobId: string, runId: string, jobName: string) => {
      clearTimer(jobId);
      const startedAt = startedAtRef.current.get(jobId) ?? Date.now();
      startedAtRef.current.set(jobId, startedAt);

      setTrackedRuns((prev) => ({
        ...prev,
        [jobId]: {
          runId,
          jobName,
          startedAt,
        },
      }));

      const schedule = (fn: () => void, delayMs: number) => {
        if (!mountedRef.current) return;
        clearTimer(jobId);
        const timer = setTimeout(() => {
          timersRef.current.delete(jobId);
          fn();
        }, delayMs);
        timersRef.current.set(jobId, timer);
      };

      const finish = (
        status: string,
        durationMs?: number | null,
        errorMessage?: string | null,
      ) => {
        if (!mountedRef.current) return;
        clearTracked(jobId);
        void Promise.all([
          queryClient.invalidateQueries({ queryKey: ["jobs"] }),
          queryClient.invalidateQueries({ queryKey: ["dashboard"] }),
          queryClient.invalidateQueries({ queryKey: ["logs"] }),
        ]);

        const toastId = `run-${jobId}`;
        const action = {
          label: "View Log",
          onClick: () => navigate(`/logs?open=${encodeURIComponent(runId)}`),
        };
        if (status === "SUCCEEDED") {
          toast.success(`${jobName} succeeded`, {
            id: toastId,
            description: `Completed in ${formatDuration(durationMs)}`,
            action,
          });
        } else if (status === "SKIPPED") {
          toast.info(`${jobName} skipped`, {
            id: toastId,
            description: errorMessage || undefined,
            action,
          });
        } else {
          const verb = status === "TIMEOUT" ? "timed out" : "failed";
          toast.error(`${jobName} ${verb}`, {
            id: toastId,
            description: errorMessage || undefined,
            action,
          });
        }
      };

      const pollOne = async () => {
        if (!mountedRef.current || settledRunsRef.current.has(runId)) return;
        try {
          const detail = await logsApi.detail(runId);
          if (!mountedRef.current || settledRunsRef.current.has(runId)) return;

          const status = detail.execution.status;
          if (status === "RUNNING") {
            schedule(() => void pollOne(), 1_200);
            return;
          }

          settledRunsRef.current.add(runId);
          const remaining = Math.max(0, 600 - (Date.now() - startedAt));
          if (remaining > 0) {
            schedule(
              () =>
                finish(
                  status,
                  detail.execution.durationMs,
                  detail.execution.errorMessage,
                ),
              remaining,
            );
            return;
          }
          finish(
            status,
            detail.execution.durationMs,
            detail.execution.errorMessage,
          );
        } catch {
          if (!mountedRef.current || settledRunsRef.current.has(runId)) return;
          if (Date.now() - startedAt > 15_000) {
            settledRunsRef.current.add(runId);
            clearTracked(jobId);
            toast.dismiss(`run-${jobId}`);
            return;
          }
          schedule(() => void pollOne(), 1_200);
        }
      };

      schedule(() => void pollOne(), 500);
    },
    [clearTimer, clearTracked, navigate, queryClient],
  );

  const value = useMemo<RunTrackerContextValue>(
    () => ({ trackedRuns, beginRun, attachRun, failRun }),
    [trackedRuns, beginRun, attachRun, failRun],
  );

  return (
    <RunTrackerContext.Provider value={value}>
      {children}
    </RunTrackerContext.Provider>
  );
}

export function useRunTracker(): RunTrackerContextValue {
  const ctx = useContext(RunTrackerContext);
  if (!ctx) {
    throw new Error("useRunTracker must be used within RunTrackerProvider");
  }
  return ctx;
}
