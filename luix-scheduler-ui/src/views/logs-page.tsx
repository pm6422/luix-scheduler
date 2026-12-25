import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSearchParams } from "react-router-dom";
import {
  ActionIconButton,
  ActionTooltip,
  actionIconButtonClass,
  BaseDialog,
  Button,
  ConfirmDialog,
  Dialog,
  InlineLoading,
  Label,
  LoadingButton,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  SimpleTable,
  getErrorMessage,
  type SimpleColumn,
} from "@luixtech/ui";
import {
  EyeIcon as EyeBoldDuotone,
  TrashBin2Icon as TrashBin2BoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { toast } from "sonner";
import { StatusBadge, type BadgeTone } from "@/components/status-badge";
import { jobsApi, logsApi, type LogView } from "@/lib/api";
import { formatDuration, useAuth } from "@/lib/auth-context";

const ALL_VALUE = "__ALL__";
const STATUSES = ["SUCCEEDED", "RUNNING", "FAILED", "TIMEOUT", "SKIPPED"];
const CLEANUP_STATUSES = ["SUCCEEDED", "FAILED", "TIMEOUT", "SKIPPED"];
const TIME_RANGES = [
  { value: "720", label: "Older than 30 days" },
  { value: "168", label: "Older than 7 days" },
  { value: "24", label: "Older than 24 hours" },
  { value: "0", label: "All matching logs" },
] as const;

function statusTone(status: string): BadgeTone {
  if (status === "SUCCEEDED") return "emerald";
  if (status === "RUNNING") return "blue";
  if (status === "TIMEOUT") return "amber";
  if (status === "SKIPPED") return "neutral";
  return "rose";
}

function formatTrigger(triggerType: string, attempt: number): string {
  return attempt > 1 ? `${triggerType} #${attempt}` : triggerType;
}

export function LogsPage() {
  const { user, formatTime } = useAuth();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();

  const jobId = searchParams.get("jobId") || "";
  const status = searchParams.get("status") || "";
  const page = Number(searchParams.get("page") || "0");
  const size = Number(searchParams.get("size") || "20");
  // The open log is part of the URL, so that "View Log" in a toast also works on this page.
  const selectedId = searchParams.get("open");
  const setSelectedId = useCallback(
    (id: string | null) =>
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          if (id) next.set("open", id);
          else next.delete("open");
          return next;
        },
        { replace: true },
      ),
    [setSearchParams],
  );

  // Batch cleanup dialog state
  const [cleanupOpen, setCleanupOpen] = useState(false);
  const [cleanupJobId, setCleanupJobId] = useState(ALL_VALUE);
  const [cleanupStatus, setCleanupStatus] = useState(ALL_VALUE);
  const [cleanupHours, setCleanupHours] = useState("168");

  const { data, isLoading, isFetching, refetch } = useQuery({
    queryKey: ["logs", jobId, status, page, size],
    queryFn: () =>
      logsApi.list({
        jobId: jobId || undefined,
        status: status || undefined,
        page,
        size,
      }),
    refetchInterval: (q) => (q.state.data?.hasRunning ? 4_000 : false),
  });

  const { data: jobs = [] } = useQuery({
    queryKey: ["jobs", "all"],
    queryFn: () => jobsApi.list(),
  });

  const { data: detail, error: detailError } = useQuery<LogView>({
    queryKey: ["logs", "detail", selectedId],
    queryFn: () => logsApi.detail(selectedId!),
    enabled: Boolean(selectedId),
    refetchInterval: (q) =>
      q.state.data?.execution.status === "RUNNING" ? 2_000 : false,
  });

  const cleanupParams = useMemo(() => {
    const hours = Number(cleanupHours);
    return {
      jobId: cleanupJobId !== ALL_VALUE ? cleanupJobId : undefined,
      status: cleanupStatus !== ALL_VALUE ? cleanupStatus : undefined,
      olderThanHours: hours > 0 ? hours : undefined,
    };
  }, [cleanupJobId, cleanupStatus, cleanupHours]);

  const { data: cleanupPreview, isFetching: previewLoading } = useQuery({
    queryKey: ["logs", "cleanup-preview", cleanupParams],
    queryFn: () => logsApi.previewCleanup(cleanupParams),
    enabled: cleanupOpen && Boolean(user?.isAdmin),
  });

  const refreshAll = useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["logs"] }),
      queryClient.invalidateQueries({ queryKey: ["dashboard"] }),
    ]);
  }, [queryClient]);

  const handleDeleteOne = useCallback(
    async (id: string) => {
      try {
        await logsApi.delete(id);
        if (selectedId === id) {
          setSelectedId(null);
        }
        toast.success("Execution log deleted.");
        await refreshAll();
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [refreshAll, selectedId, setSelectedId],
  );

  const cleanupMutation = useMutation({
    mutationFn: () => logsApi.cleanup(cleanupParams),
    onSuccess: async (res) => {
      setCleanupOpen(false);
      toast.success(
        res.deletedCount === 1
          ? "Deleted 1 execution log."
          : `Deleted ${res.deletedCount} execution logs.`,
      );
      await refreshAll();
    },
    onError: (err) => {
      toast.error(getErrorMessage(err));
    },
  });

  const openCleanupDialog = () => {
    setCleanupJobId(jobId || ALL_VALUE);
    setCleanupStatus(
      status && status !== "RUNNING" ? status : ALL_VALUE,
    );
    setCleanupHours("168");
    setCleanupOpen(true);
  };

  const updateParam = (key: string, val: string) => {
    const next = new URLSearchParams(searchParams);
    if (val && val !== ALL_VALUE) next.set(key, val);
    else next.delete(key);
    if (key !== "page") next.delete("page");
    setSearchParams(next);
  };

  const columns = useMemo<SimpleColumn<LogView>[]>(
    () => [
      {
        key: "jobName",
        header: "Job",
        cell: (item) => (
          <div className="flex flex-col gap-0.5 min-w-[160px]">
            <div className="flex items-center gap-2">
              <span className="font-semibold text-sm truncate">
                {item.jobName}
              </span>
              <StatusBadge tone="neutral">{item.projectGroup}</StatusBadge>
            </div>
            {item.execution.errorMessage && (
              <span className="text-[11px] text-rose-500/90 truncate max-w-[300px]">
                {item.execution.errorMessage}
              </span>
            )}
          </div>
        ),
      },
      {
        key: "status",
        header: "Status",
        cell: (item) => (
          <StatusBadge
            tone={statusTone(item.execution.status)}
            className={
              item.execution.status === "RUNNING" ? "animate-pulse" : undefined
            }
          >
            {item.execution.status}
          </StatusBadge>
        ),
      },
      {
        key: "trigger",
        header: "Trigger",
        cell: (item) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatTrigger(item.execution.triggerType, item.execution.attempt)}
          </span>
        ),
      },
      {
        key: "httpStatus",
        header: "Code",
        align: "right",
        cell: (item) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {item.execution.httpStatus ?? "-"}
          </span>
        ),
      },
      {
        key: "duration",
        header: "Duration",
        align: "right",
        cell: (item) => (
          <span className="text-xs text-muted-foreground tabular-nums whitespace-nowrap">
            {formatDuration(item.execution.durationMs)}
          </span>
        ),
      },
      {
        key: "startedAt",
        header: "Started At",
        cell: (item) => (
          <span className="text-xs text-muted-foreground tabular-nums whitespace-nowrap">
            {formatTime(item.execution.startedAt)}
          </span>
        ),
      },
      {
        key: "actions",
        header: "Actions",
        align: "right",
        cell: (item) => {
          const isRunning = item.execution.status === "RUNNING";
          return (
            <div
              className="flex items-center justify-end gap-1.5"
              onClick={(e) => e.stopPropagation()}
            >
              <ActionIconButton
                label="View"
                onClick={() => setSelectedId(item.execution.id)}
              >
                <EyeBoldDuotone size={16} />
              </ActionIconButton>
              {user?.isAdmin && (
                <ActionTooltip
                  label={
                    isRunning ? "Running log cannot be deleted" : "Delete"
                  }
                >
                  {isRunning ? (
                    <Button
                      type="button"
                      size="xs"
                      variant="ghost"
                      disabled
                      aria-label="Delete"
                      className={actionIconButtonClass}
                    >
                      <TrashBin2BoldDuotone size={16} />
                    </Button>
                  ) : (
                    <ConfirmDialog
                      title="Delete Execution Log"
                      message={`Delete this execution log for "${item.jobName}" permanently?`}
                      variant="destructive"
                      confirmText="Delete"
                      cancelText="Cancel"
                      onClickYes={() => handleDeleteOne(item.execution.id)}
                    >
                      <Button
                        type="button"
                        size="xs"
                        variant="ghost"
                        aria-label="Delete"
                        className={`${actionIconButtonClass} hover:text-rose-500 hover:bg-rose-500/15`}
                      >
                        <TrashBin2BoldDuotone size={16} />
                      </Button>
                    </ConfirmDialog>
                  )}
                </ActionTooltip>
              )}
            </div>
          );
        },
      },
    ],
    [formatTime, handleDeleteOne, setSelectedId, user?.isAdmin],
  );

  const matchedCount = cleanupPreview?.matchedCount ?? 0;

  return (
    <div className="space-y-4">
      {/* Page Header */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-0.5">
          <div className="flex items-center gap-2.5">
            <h1 className="text-xl sm:text-2xl font-black tracking-tight">
              Logs
            </h1>
            {data?.hasRunning && (
              <StatusBadge tone="blue" className="animate-pulse">
                LIVE
              </StatusBadge>
            )}
          </div>
          <p className="text-xs text-muted-foreground">
            Inspect real-time job runs, status/exit codes, latencies, and output
            payloads.
          </p>
        </div>

        {user?.isAdmin && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={openCleanupDialog}
            className="rounded-xl gap-1.5 text-xs bg-rose-500/10 text-rose-500 hover:bg-rose-500/20 hover:text-rose-500"
          >
            <TrashBin2BoldDuotone size={15} />
            Clean Up
          </Button>
        )}
      </div>

      {/* Simple Table (Server-side Pagination) */}
      <SimpleTable
        data={data?.page.content ?? []}
        columns={columns}
        rowKey={(item) => item.execution.id}
        loading={isLoading}
        onRefresh={() => void refetch()}
        refreshing={isFetching}
        emptyText="No records found."
        onRowClick={(item) => setSelectedId(item.execution.id)}
        pagination={{
          pageIndex: page,
          pageSize: size,
          totalCount: data?.page.totalElements ?? 0,
          onPageChange: (nextPage) =>
            updateParam("page", nextPage > 0 ? String(nextPage) : ""),
        }}
        filters={
          <>
            <Select
              value={jobId || ALL_VALUE}
              onValueChange={(v) => updateParam("jobId", v)}
            >
              <SelectTrigger className="h-8 flex-1 min-w-[140px] sm:flex-none sm:w-52 rounded-lg text-xs">
                <SelectValue placeholder="All Jobs" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL_VALUE}>All Jobs</SelectItem>
                {jobs.map((j) => (
                  <SelectItem key={j.job.id} value={j.job.id}>
                    {j.job.projectGroup} / {j.job.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>

            <Select
              value={status || ALL_VALUE}
              onValueChange={(v) => updateParam("status", v)}
            >
              <SelectTrigger className="h-8 w-auto min-w-[130px] rounded-lg text-xs">
                <SelectValue placeholder="All Statuses" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL_VALUE}>All Statuses</SelectItem>
                {STATUSES.map((s) => (
                  <SelectItem key={s} value={s}>
                    {s}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </>
        }
        renderMobileCard={(item) => (
          <div className="space-y-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <span className="font-semibold text-sm truncate">
                    {item.jobName}
                  </span>
                  <StatusBadge tone="neutral">{item.projectGroup}</StatusBadge>
                </div>
                {item.execution.errorMessage && (
                  <p className="text-[11px] text-rose-500/90 line-clamp-2 mt-0.5">
                    {item.execution.errorMessage}
                  </p>
                )}
              </div>
              <StatusBadge
                tone={statusTone(item.execution.status)}
                className={
                  item.execution.status === "RUNNING"
                    ? "animate-pulse"
                    : undefined
                }
              >
                {item.execution.status}
              </StatusBadge>
            </div>
            <div className="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums pt-1 border-t border-border/40">
              <span>
                {formatTrigger(
                  item.execution.triggerType,
                  item.execution.attempt,
                )}{" "}
                · {item.executorType === "SSH_SHELL" ? "Exit" : "HTTP"}{" "}
                {item.execution.httpStatus ?? "-"} ·{" "}
                {formatDuration(item.execution.durationMs)}
              </span>
              <span>{formatTime(item.execution.startedAt)}</span>
            </div>
          </div>
        )}
      />

      {/* Batch Cleanup Dialog */}
      <Dialog open={cleanupOpen} onOpenChange={setCleanupOpen}>
        <BaseDialog
          title="Clean Up Logs"
          description="Permanently remove historical execution logs matching the selected criteria."
          size="md"
          closeOnOutsideClick={false}
          closeOnEscape={!cleanupMutation.isPending}
          footer={
            <div className="flex items-center justify-end gap-2 w-full">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                className="rounded-xl"
                disabled={cleanupMutation.isPending}
                onClick={() => setCleanupOpen(false)}
              >
                Cancel
              </Button>
              <LoadingButton
                type="button"
                variant="destructive"
                size="sm"
                className="rounded-xl"
                loading={cleanupMutation.isPending}
                disabled={previewLoading || matchedCount === 0}
                onClick={() => cleanupMutation.mutate()}
              >
                {matchedCount === 1
                  ? "Delete 1 Log"
                  : `Delete ${matchedCount} Logs`}
              </LoadingButton>
            </div>
          }
        >
          <div className="space-y-4">
            <div className="space-y-2">
              <Label className="ml-0.5 text-xs font-bold text-foreground/90">Job</Label>
              <Select value={cleanupJobId} onValueChange={setCleanupJobId}>
                <SelectTrigger className="w-full min-w-0 text-base md:text-sm">
                  <SelectValue placeholder="All Jobs" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={ALL_VALUE}>All Jobs</SelectItem>
                  {jobs.map((j) => (
                    <SelectItem key={j.job.id} value={j.job.id}>
                      {j.job.projectGroup} / {j.job.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-2">
                <Label className="ml-0.5 text-xs font-bold text-foreground/90">Status</Label>
                <Select value={cleanupStatus} onValueChange={setCleanupStatus}>
                  <SelectTrigger className="w-full min-w-0 text-base md:text-sm">
                    <SelectValue placeholder="All Statuses" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value={ALL_VALUE}>All Statuses</SelectItem>
                    {CLEANUP_STATUSES.map((s) => (
                      <SelectItem key={s} value={s}>
                        {s}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-2">
                <Label className="ml-0.5 text-xs font-bold text-foreground/90">Time Range</Label>
                <Select value={cleanupHours} onValueChange={setCleanupHours}>
                  <SelectTrigger className="w-full min-w-0 text-base md:text-sm">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {TIME_RANGES.map((r) => (
                      <SelectItem key={r.value} value={r.value}>
                        {r.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>

            {/* Live matched count preview */}
            <div className="rounded-xl border border-border/60 p-3 space-y-1 text-xs">
              <div className="flex items-center justify-between gap-2">
                <span className="text-muted-foreground">Matching logs</span>
                <span className="font-bold tabular-nums text-foreground">
                  {previewLoading ? "Calculating..." : matchedCount}
                </span>
              </div>
              <p className="text-xs text-muted-foreground">
                RUNNING executions are always preserved.
                {cleanupPreview && cleanupPreview.retentionDays > 0
                  ? ` Auto-retention cleans logs older than ${cleanupPreview.retentionDays} days daily at 03:30.`
                  : ""}
              </p>
            </div>
          </div>
        </BaseDialog>
      </Dialog>

      {/* Log Detail Dialog */}
      <Dialog
        open={Boolean(selectedId)}
        onOpenChange={(open) => !open && setSelectedId(null)}
      >
        <BaseDialog title="Log Detail" size="lg">
          {!detail && detailError ? (
            <p className="py-8 text-center text-sm text-muted-foreground">
              {getErrorMessage(detailError)}
            </p>
          ) : !detail ? (
            <InlineLoading className="py-8" />
          ) : (
            <div className="space-y-4 text-xs">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="text-sm font-bold">{detail.jobName}</div>
                  <div className="text-[11px] text-muted-foreground tabular-nums">
                    Run ID: {detail.execution.id}
                  </div>
                </div>
                <StatusBadge
                  tone={statusTone(detail.execution.status)}
                  className={
                    detail.execution.status === "RUNNING"
                      ? "animate-pulse"
                      : undefined
                  }
                >
                  {detail.execution.status}
                </StatusBadge>
              </div>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 rounded-xl bg-muted/40 p-3 tabular-nums">
                <div>
                  <div className="text-[10px] font-bold uppercase text-muted-foreground">
                    Trigger
                  </div>
                  <div className="font-semibold mt-0.5">
                    {formatTrigger(
                      detail.execution.triggerType,
                      detail.execution.attempt,
                    )}
                  </div>
                </div>
                <div>
                  <div className="text-[10px] font-bold uppercase text-muted-foreground">
                    {detail.executorType === "SSH_SHELL"
                      ? "Exit Code"
                      : "HTTP Status"}
                  </div>
                  <div className="font-semibold mt-0.5">
                    {detail.execution.httpStatus ?? "-"}
                  </div>
                </div>
                <div>
                  <div className="text-[10px] font-bold uppercase text-muted-foreground">
                    Duration
                  </div>
                  <div className="font-semibold mt-0.5">
                    {formatDuration(detail.execution.durationMs)}
                  </div>
                </div>
                <div>
                  <div className="text-[10px] font-bold uppercase text-muted-foreground">
                    Group
                  </div>
                  <div className="font-semibold mt-0.5">
                    {detail.projectGroup}
                  </div>
                </div>
                <div className="col-span-2">
                  <div className="text-[10px] font-bold uppercase text-muted-foreground">
                    Started At
                  </div>
                  <div className="mt-0.5">
                    {formatTime(detail.execution.startedAt)}
                  </div>
                </div>
                <div className="col-span-2">
                  <div className="text-[10px] font-bold uppercase text-muted-foreground">
                    Finished At
                  </div>
                  <div className="mt-0.5">
                    {formatTime(detail.execution.finishedAt)}
                  </div>
                </div>
              </div>
              {detail.execution.errorMessage && (
                <pre className="rounded-xl bg-rose-500/10 border border-rose-500/20 text-rose-400 p-3 font-mono text-[11px] whitespace-pre-wrap break-all">
                  {detail.execution.errorMessage}
                </pre>
              )}
              {detail.execution.responseSnippet && (
                <pre className="rounded-xl bg-muted/40 p-3 font-mono text-[11px] whitespace-pre-wrap break-all max-h-72 overflow-y-auto">
                  {detail.execution.responseSnippet}
                </pre>
              )}
            </div>
          )}
        </BaseDialog>
      </Dialog>
    </div>
  );
}
