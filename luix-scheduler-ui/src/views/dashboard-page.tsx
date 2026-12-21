import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { Button, InlineLoading, cn } from "@luixtech/ui";
import {
  AltArrowRightLinear,
  CheckCircleBoldDuotone,
  ClockCircleBoldDuotone,
  RefreshLinear,
} from "solar-icon-set";
import { dashboardApi } from "@/lib/api";
import { formatDuration, useAuth } from "@/lib/auth-context";

function formatRelativeTime(iso?: string | null): string {
  if (!iso) return "";
  const diffMs = new Date(iso).getTime() - Date.now();
  const absSec = Math.round(Math.abs(diffMs) / 1000);
  const future = diffMs >= 0;

  if (absSec < 5) return future ? "now" : "just now";
  let label: string;
  if (absSec < 60) label = `${absSec}s`;
  else if (absSec < 3600) label = `${Math.floor(absSec / 60)}m`;
  else if (absSec < 86400) label = `${Math.floor(absSec / 3600)}h`;
  else label = `${Math.floor(absSec / 86400)}d`;

  return future ? `in ${label}` : `${label} ago`;
}

function formatElapsed(iso?: string | null, now = Date.now()): string {
  if (!iso) return "0s";
  const elapsedMs = Math.max(0, now - new Date(iso).getTime());
  return formatDuration(elapsedMs);
}

const UPTIME_BARS = 32;

export function DashboardPage() {
  const { formatTime } = useAuth();
  const [nowMs, setNowMs] = useState(() => Date.now());

  const { data, isLoading, refetch, isFetching } = useQuery({
    queryKey: ["dashboard"],
    queryFn: dashboardApi.getStats,
    refetchInterval: (query) => {
      const d = query.state.data;
      return (d?.runningJobs?.length ?? 0) > 0 || (d?.runningCount ?? 0) > 0
        ? 3_000
        : 15_000;
    },
  });

  const runningJobs = data?.runningJobs ?? [];

  useEffect(() => {
    if (runningJobs.length === 0) return;
    const timer = window.setInterval(() => {
      setNowMs(Date.now());
    }, 1_000);
    return () => window.clearInterval(timer);
  }, [runningJobs.length]);

  if (isLoading || !data) {
    return <InlineLoading className="py-16" />;
  }

  const pausedJobs = Math.max(0, data.totalJobs - data.enabledJobs);
  const total24h = data.executions24h;
  const failedBars =
    total24h > 0 && data.failed24h > 0
      ? Math.max(1, Math.round((data.failed24h / total24h) * UPTIME_BARS))
      : 0;
  const passedBars = total24h > 0 ? UPTIME_BARS - failedBars : 0;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-black tracking-tight">
            Dashboard
          </h1>
        </div>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => void refetch()}
          className="group h-8 px-2.5 gap-1.5 text-xs font-medium rounded-lg bg-muted/40 text-muted-foreground hover:bg-muted/70 hover:text-foreground active:scale-95 transition-all"
        >
          <RefreshLinear
            size={14}
            className={
              isFetching
                ? "animate-spin"
                : "transition-transform duration-300 group-hover:rotate-45"
            }
          />
          Refresh
        </Button>
      </div>

      {/* Hero Observability Surface */}
      <div className="relative rounded-3xl bg-card ring-1 ring-border/50 dark:ring-white/[0.06] overflow-hidden">
        <div className="p-5 sm:p-6 lg:p-7 grid grid-cols-1 lg:grid-cols-12 gap-6 items-center">
          {/* Left: Sculptural Success Rate + 32-Bar Status Strip */}
          <div className="lg:col-span-7 space-y-4">
            <div className="flex items-baseline justify-between gap-4">
              <div className="space-y-1">
                <div className="flex items-center gap-2 text-[11px] font-semibold uppercase tracking-widest text-muted-foreground">
                  <span
                    className={cn(
                      "size-2 rounded-full",
                      data.runningCount > 0
                        ? "bg-blue-500 animate-pulse"
                        : data.failed24h > 0 && data.succeeded24h === 0
                          ? "bg-rose-500"
                          : "bg-emerald-500",
                    )}
                  />
                  24h Success Rate
                </div>
                <div className="flex items-baseline gap-3">
                  <span className="text-4xl sm:text-5xl font-black tracking-tighter tabular-nums leading-none">
                    {data.successRate24h}
                  </span>
                  <span className="text-xs font-medium text-muted-foreground tabular-nums">
                    {data.succeeded24h} passed
                    {data.failed24h > 0 && (
                      <>
                        {" · "}
                        <span className="text-rose-500">
                          {data.failed24h} failed
                        </span>
                      </>
                    )}
                  </span>
                </div>
              </div>
              <span className="hidden sm:inline text-[11px] font-medium text-muted-foreground tabular-nums">
                Last 24 hours
              </span>
            </div>

            {/* 32-Bar Uptime Pulse Strip */}
            <div
              className="flex items-center gap-[3px] sm:gap-1 h-7"
              aria-label={`24h success rate ${data.successRate24h}`}
            >
              {Array.from({ length: UPTIME_BARS }).map((_, idx) => {
                const isEmpty = total24h === 0;
                const isFailed = !isEmpty && idx >= passedBars;
                return (
                  <span
                    key={idx}
                    className={cn(
                      "flex-1 h-full rounded-[3px] transition-all duration-300",
                      isEmpty
                        ? "bg-muted/50"
                        : isFailed
                          ? "bg-rose-500/85 hover:bg-rose-500"
                          : "bg-emerald-500/75 hover:bg-emerald-500",
                    )}
                  />
                );
              })}
            </div>
          </div>

          {/* Right: 3-Column Metric Cluster */}
          <div className="lg:col-span-5 grid grid-cols-3 divide-x divide-border/40 border-t lg:border-t-0 lg:border-l border-border/40 pt-5 lg:pt-0 lg:pl-6">
            <Link
              to="/jobs"
              className="group px-2 sm:px-3 space-y-1.5 text-center"
            >
              <div className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground group-hover:text-foreground transition-colors">
                Active
              </div>
              <div className="flex items-baseline justify-center gap-1 tabular-nums">
                <span className="text-2xl sm:text-3xl font-bold tracking-tight">
                  {data.enabledJobs}
                </span>
                <span className="text-xs text-muted-foreground">
                  /{data.totalJobs}
                </span>
              </div>
              <div className="text-[11px] text-muted-foreground truncate">
                {pausedJobs === 0 ? "All enabled" : `${pausedJobs} paused`}
              </div>
            </Link>

            <Link
              to="/logs?status=RUNNING"
              className="group px-2 sm:px-3 space-y-1.5 text-center"
            >
              <div className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground group-hover:text-foreground transition-colors">
                Running
              </div>
              <div className="text-2xl sm:text-3xl font-bold tracking-tight tabular-nums">
                {data.runningCount}
              </div>
              <div className="text-[11px] text-muted-foreground truncate">
                {data.runningCount > 0 ? "Executing" : "Idle"}
              </div>
            </Link>

            <Link
              to="/logs"
              className="group px-2 sm:px-3 space-y-1.5 text-center"
            >
              <div className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground group-hover:text-foreground transition-colors">
                24h Runs
              </div>
              <div className="text-2xl sm:text-3xl font-bold tracking-tight tabular-nums">
                {data.executions24h}
              </div>
              <div className="text-[11px] text-muted-foreground truncate">
                Total triggers
              </div>
            </Link>
          </div>
        </div>
      </div>

      {/* Bottom Operational Feeds (1:1) */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5 items-start">
        {/* Left: Running Now & Schedule Queue */}
        <div className="space-y-5">
          {runningJobs.length > 0 && (
            <section className="space-y-3">
              <div className="flex items-center justify-between px-1">
                <h2 className="flex items-center gap-2 text-xs font-semibold uppercase tracking-widest text-muted-foreground">
                  <span className="size-2 rounded-full bg-blue-500 animate-pulse" />
                  Running Now
                  <span className="text-[10px] font-bold text-blue-500 bg-blue-500/10 rounded px-1.5 py-0.5 tabular-nums">
                    {runningJobs.length}
                  </span>
                </h2>
                <Link
                  to="/logs?status=RUNNING"
                  className="group inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground transition-colors"
                >
                  Logs
                  <AltArrowRightLinear
                    size={13}
                    className="transition-transform group-hover:translate-x-0.5"
                  />
                </Link>
              </div>

              <div className="space-y-2.5">
                {runningJobs.map((item) => (
                  <div
                    key={item.execution.id}
                    className="border-beam-card min-h-18 flex"
                  >
                    <Link
                      to={`/logs?open=${encodeURIComponent(item.execution.id)}`}
                      className="group flex w-full flex-1 items-center rounded-[14.5px] bg-card px-4 py-3.5 transition-colors hover:bg-card/90"
                    >
                      <div className="flex w-full items-center justify-between gap-3">
                        <div className="min-w-0 space-y-1">
                          <div className="flex items-center gap-2">
                            <span className="text-[9px] font-bold uppercase tracking-wider text-blue-500 bg-blue-500/10 rounded px-1.5 py-0.5 shrink-0">
                              Running
                            </span>
                            <span className="text-sm font-semibold text-foreground truncate">
                              {item.jobName}
                            </span>
                          </div>
                          <div className="flex items-center gap-2 text-xs text-muted-foreground flex-wrap">
                            <span>{item.projectGroup}</span>
                            <span className="opacity-40">·</span>
                            <span className="uppercase">
                              {item.execution.triggerType}
                            </span>
                            {item.execution.attempt > 1 && (
                              <>
                                <span className="opacity-40">·</span>
                                <span>Attempt #{item.execution.attempt}</span>
                              </>
                            )}
                          </div>
                        </div>

                        <div className="text-right shrink-0 tabular-nums space-y-1">
                          <div className="text-sm font-bold text-blue-500">
                            {formatElapsed(item.execution.startedAt, nowMs)}
                          </div>
                          <div className="text-xs text-muted-foreground">
                            {formatTime(item.execution.startedAt)}
                          </div>
                        </div>
                      </div>
                    </Link>
                  </div>
                ))}
              </div>
            </section>
          )}

          <section className="space-y-3">
            <div className="flex items-center justify-between px-1">
              <h2 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
                Upcoming Runs
              </h2>
              <Link
                to="/jobs"
                className="group inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground transition-colors"
              >
                Jobs
                <AltArrowRightLinear
                  size={13}
                  className="transition-transform group-hover:translate-x-0.5"
                />
              </Link>
            </div>

            {data.upcomingJobs.length === 0 ? (
              <div className="rounded-2xl bg-card ring-1 ring-border/50 dark:ring-white/[0.06] py-12 flex flex-col items-center justify-center gap-2 text-muted-foreground">
                <ClockCircleBoldDuotone size={20} className="opacity-40" />
                <span className="text-xs">No records found.</span>
              </div>
            ) : (
              <div className="space-y-2.5">
                {data.upcomingJobs.map((job, idx) => {
                  const content = (
                    <div className="flex w-full items-center justify-between gap-3">
                      <div className="min-w-0 space-y-1">
                        <div className="flex items-center gap-2">
                          {idx === 0 && (
                            <span className="text-[9px] font-bold uppercase tracking-wider text-blue-500 bg-blue-500/10 rounded px-1.5 py-0.5 shrink-0">
                              Next
                            </span>
                          )}
                          <span className="text-sm font-semibold text-foreground truncate">
                            {job.name}
                          </span>
                        </div>
                        <div className="flex items-center gap-2 text-xs text-muted-foreground flex-wrap">
                          <span>{job.projectGroup}</span>
                          {job.cronExpr && (
                            <>
                              <span className="opacity-40">·</span>
                              <code className="font-mono text-foreground/75">
                                {job.cronExpr}
                              </code>
                            </>
                          )}
                        </div>
                      </div>

                      <div className="text-right shrink-0 tabular-nums space-y-1">
                        <div className="text-sm font-bold text-foreground">
                          {formatRelativeTime(job.nextRunAt)}
                        </div>
                        <div className="text-xs text-muted-foreground">
                          {formatTime(job.nextRunAt)}
                        </div>
                      </div>
                    </div>
                  );

                  return (
                    <Link
                      key={job.id}
                      to="/jobs"
                      className="group flex min-h-18 items-center rounded-2xl bg-card ring-1 ring-border/50 dark:ring-white/[0.06] hover:ring-border px-4 py-3.5 transition-all"
                    >
                      {content}
                    </Link>
                  );
                })}
              </div>
            )}
          </section>
        </div>

        {/* Right: Incident Log Stream */}
        <section className="space-y-3">
          <div className="flex items-center justify-between px-1">
            <h2 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              Recent Failures & Timeouts
            </h2>
            <Link
              to="/logs"
              className="group inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground transition-colors"
            >
              Logs
              <AltArrowRightLinear
                size={13}
                className="transition-transform group-hover:translate-x-0.5"
              />
            </Link>
          </div>

          <div className="rounded-2xl bg-card ring-1 ring-border/50 dark:ring-white/[0.06] overflow-hidden">
            {data.recentFailures.length === 0 ? (
              <div className="py-12 flex flex-col items-center justify-center gap-2 text-muted-foreground">
                <CheckCircleBoldDuotone
                  size={22}
                  className="text-emerald-500/75"
                />
                <span className="text-xs font-medium text-foreground">
                  No recent incidents
                </span>
                <span className="text-[11px] text-muted-foreground">
                  All scheduled jobs completed cleanly.
                </span>
              </div>
            ) : (
              <div className="divide-y divide-border/40">
                {data.recentFailures.map((item) => {
                  const isTimeout = item.execution.status === "TIMEOUT";
                  return (
                    <Link
                      key={item.execution.id}
                      to={`/logs?open=${encodeURIComponent(item.execution.id)}`}
                      className="group flex min-h-18 items-center justify-between gap-3 px-4 py-3.5 hover:bg-muted/30 transition-colors"
                    >
                      <div className="flex items-center gap-3 min-w-0 flex-1">
                        {/* Terminal HTTP / Status Tag */}
                        <span
                          className={cn(
                            "font-mono text-[11px] font-bold w-11 text-center py-1 rounded-lg shrink-0 tabular-nums",
                            isTimeout
                              ? "bg-amber-500/12 text-amber-500"
                              : "bg-rose-500/12 text-rose-500",
                          )}
                        >
                          {item.execution.httpStatus ??
                            (isTimeout ? "TIME" : "ERR")}
                        </span>

                        <div className="min-w-0 flex-1 space-y-1">
                          <div className="flex items-center gap-2">
                            <span className="text-sm font-medium text-foreground truncate">
                              {item.jobName}
                            </span>
                            {item.execution.durationMs != null && (
                              <span className="text-[11px] text-muted-foreground/70 tabular-nums hidden sm:inline shrink-0">
                                {formatDuration(item.execution.durationMs)}
                              </span>
                            )}
                          </div>
                          <p className="text-xs text-muted-foreground truncate">
                            {item.execution.errorMessage || "-"}
                          </p>
                        </div>
                      </div>

                      <div className="flex items-center gap-2 shrink-0 text-right tabular-nums">
                        <span className="text-xs text-muted-foreground">
                          {formatRelativeTime(item.execution.startedAt)}
                        </span>
                        <AltArrowRightLinear
                          size={14}
                          className="text-muted-foreground/30 group-hover:text-foreground group-hover:translate-x-0.5 transition-all hidden sm:block"
                        />
                      </div>
                    </Link>
                  );
                })}
              </div>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}
