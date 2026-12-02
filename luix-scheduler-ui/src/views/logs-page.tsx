import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router-dom";
import {
  Badge,
  BaseDialog,
  Dialog,
  InlineLoading,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  SimpleTable,
  type SimpleColumn,
} from "@luixtech/ui";
import { EyeBoldDuotone } from "solar-icon-set";
import { jobsApi, logsApi, type LogView } from "@/lib/api";
import { formatDuration, useAuth } from "@/lib/auth-context";
import { ActionIconButton } from "@luixtech/ui";

const ALL_VALUE = "__ALL__";
const STATUSES = ["SUCCEEDED", "RUNNING", "FAILED", "TIMEOUT", "SKIPPED"];

function statusBadgeClass(status: string) {
  if (status === "SUCCEEDED")
    return "bg-emerald-500/15 text-emerald-500 border-0 text-[10px] font-bold";
  if (status === "RUNNING")
    return "bg-blue-500/15 text-blue-500 border-0 text-[10px] font-bold animate-pulse";
  if (status === "TIMEOUT")
    return "bg-amber-500/15 text-amber-500 border-0 text-[10px] font-bold";
  if (status === "SKIPPED")
    return "bg-muted text-muted-foreground border-0 text-[10px] font-bold";
  return "bg-rose-500/15 text-rose-500 border-0 text-[10px] font-bold";
}

function formatTrigger(triggerType: string, attempt: number): string {
  return attempt > 1 ? `${triggerType} #${attempt}` : triggerType;
}

export function LogsPage() {
  const { formatTime } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();

  const jobId = searchParams.get("jobId") || "";
  const status = searchParams.get("status") || "";
  const page = Number(searchParams.get("page") || "0");
  const size = Number(searchParams.get("size") || "20");
  const [selectedId, setSelectedId] = useState<string | null>(
    searchParams.get("open"),
  );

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

  const { data: detail } = useQuery<LogView>({
    queryKey: ["logs", "detail", selectedId],
    queryFn: () => logsApi.detail(selectedId!),
    enabled: Boolean(selectedId),
  });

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
              <Badge variant="secondary" className="text-[10px]">
                {item.projectGroup}
              </Badge>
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
          <Badge className={statusBadgeClass(item.execution.status)}>
            {item.execution.status}
          </Badge>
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
        header: "HTTP",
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
        cell: (item) => (
          <div className="flex items-center justify-end">
            <ActionIconButton
              label="View"
              onClick={(e) => {
                e.stopPropagation();
                setSelectedId(item.execution.id);
              }}
            >
              <EyeBoldDuotone size={16} />
            </ActionIconButton>
          </div>
        ),
      },
    ],
    [formatTime],
  );

  return (
    <div className="space-y-4">
      {/* Page Header */}
      <div className="space-y-0.5">
        <div className="flex items-center gap-2.5">
          <h1 className="text-xl sm:text-2xl font-black tracking-tight">
            Logs
          </h1>
          {data?.hasRunning && (
            <Badge className="bg-blue-500/15 text-blue-500 border-0 text-[10px] font-bold animate-pulse">
              LIVE
            </Badge>
          )}
        </div>
        <p className="text-xs text-muted-foreground">
          Inspect real-time job runs, HTTP status codes, latencies, and response
          payloads.
        </p>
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
                  <Badge variant="secondary" className="text-[10px]">
                    {item.projectGroup}
                  </Badge>
                </div>
                {item.execution.errorMessage && (
                  <p className="text-[11px] text-rose-500/90 line-clamp-2 mt-0.5">
                    {item.execution.errorMessage}
                  </p>
                )}
              </div>
              <Badge className={statusBadgeClass(item.execution.status)}>
                {item.execution.status}
              </Badge>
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

      {/* Log Detail Dialog */}
      <Dialog
        open={Boolean(selectedId)}
        onOpenChange={(open) => !open && setSelectedId(null)}
      >
        <BaseDialog title="Log Detail" size="lg">
          {!detail ? (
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
                <Badge className={statusBadgeClass(detail.execution.status)}>
                  {detail.execution.status}
                </Badge>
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
