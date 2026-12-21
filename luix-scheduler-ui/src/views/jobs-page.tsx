import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import {
  Button,
  ConfirmDialog,
  Dialog,
  FormControl,
  FormDialog,
  FormField,
  FormFieldCombobox,
  FormFieldInput,
  FormFieldSelect,
  FormFieldSwitch,
  FormItem,
  FormLabel,
  FormMessage,
  Input,
  RequiredFormLabel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  SimpleTable,
  Switch,
  Textarea,
  getErrorMessage,
  type SimpleColumn,
} from "@luixtech/ui";
import {
  AddCircleLinear,
  CopyBoldDuotone,
  HistoryBoldDuotone,
  InfoCircleLinear,
  PenBoldDuotone,
  PlayCircleBoldDuotone,
  RefreshLinear,
  TrashBin2BoldDuotone,
} from "solar-icon-set";
import { toast } from "sonner";
import { StatusBadge } from "@/components/status-badge";
import {
  accountApi,
  credentialsApi,
  jobsApi,
  logsApi,
  type JobForm,
  type JobView,
} from "@/lib/api";
import { formatDuration, useAuth } from "@/lib/auth-context";
import { jobFormSchema, mergeFormDefaults } from "@/lib/schemas";
import {
  ActionIconButton,
  ActionTooltip,
  actionIconButtonClass,
} from "@luixtech/ui";

const CRON_PRESETS = [
  { label: "Every min", expr: "0 * * * * *" },
  { label: "Every 5 min", expr: "0 0/5 * * * *" },
  { label: "Hourly", expr: "0 0 * * * *" },
  { label: "Daily 02:00", expr: "0 0 2 * * *" },
  { label: "Weekdays 17:00", expr: "0 0 17 * * MON-FRI" },
] as const;

const EMPTY_JOB: JobForm = {
  name: "",
  projectGroup: "default",
  enabled: true,
  scheduleType: "CRON",
  cronExpr: "0 0/5 * * * *",
  intervalSec: 60,
  onceRunAt: "",
  timezone: "UTC",
  executorType: "HTTP",
  httpUrl: "",
  httpMethod: "POST",
  httpHeadersText: "",
  httpBody: "",
  httpExpectedStatus: "",
  sshHost: "",
  sshPort: 22,
  sshWorkingDir: "",
  sshCommandMode: "COMMAND",
  sshCommand: "",
  credentialId: "",
  executionMode: "SYNC",
  timeoutSec: 30,
  maxRetries: 0,
  retryBackoffSec: 5,
  concurrencyPolicy: "FORBID",
};

function buildCloneName(sourceName: string, existingNames: Set<string>): string {
  const trimmed = sourceName.trim();
  const base = trimmed.replace(/\s+\(Copy(?:\s+\d+)?\)$/i, "") || trimmed;
  let candidate = `${base} (Copy)`;
  let index = 2;
  while (existingNames.has(candidate)) {
    candidate = `${base} (Copy ${index})`;
    index += 1;
  }
  return candidate;
}

type TrackedRun = {
  runId: string | null;
  jobName: string;
  startedAt: number;
};

export function JobsPage() {
  const { user, formatTime } = useAuth();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [groupFilter, setGroupFilter] = useState("ALL");
  const [statusFilter, setStatusFilter] = useState("ALL");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [cloning, setCloning] = useState(false);
  const [trackedRuns, setTrackedRuns] = useState<Record<string, TrackedRun>>({});
  const settledRunsRef = useRef<Set<string>>(new Set());
  const hasTrackedRuns = Object.keys(trackedRuns).length > 0;
  const [cronPreview, setCronPreview] = useState<{
    nextRuns: string[];
    error: string | null;
  } | null>(null);

  const form = useForm<JobForm>({
    resolver: zodResolver(jobFormSchema) as any,
    defaultValues: EMPTY_JOB,
  });

  const watchedScheduleType = form.watch("scheduleType");
  const watchedCronExpr = form.watch("cronExpr");
  const watchedTimezone = form.watch("timezone");
  const watchedExecutorType = form.watch("executorType");
  const watchedExecutionMode = form.watch("executionMode");
  const watchedSshCommandMode = form.watch("sshCommandMode") || "COMMAND";
  const watchedSshCommand = form.watch("sshCommand") || "";

  const {
    data: jobs = [],
    isLoading,
    isFetching,
    refetch,
  } = useQuery({
    queryKey: ["jobs"],
    queryFn: () => jobsApi.list(),
    refetchInterval: (q) =>
      hasTrackedRuns || q.state.data?.some((j) => j.running) ? 1_500 : false,
  });

  const { data: groups = [] } = useQuery({
    queryKey: ["jobs", "groups"],
    queryFn: jobsApi.groups,
  });

  const { data: credentials = [] } = useQuery({
    queryKey: ["credentials"],
    queryFn: credentialsApi.list,
    enabled: Boolean(user?.isAdmin),
  });

  const { data: timezones = [] } = useQuery({
    queryKey: ["account", "timezones"],
    queryFn: accountApi.listTimezones,
  });

  const invalidate = useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["jobs"] }),
      queryClient.invalidateQueries({ queryKey: ["jobs", "groups"] }),
    ]);
  }, [queryClient]);

  const filteredData = useMemo(
    () =>
      jobs.filter((item) => {
        if (groupFilter !== "ALL" && item.job.projectGroup !== groupFilter) {
          return false;
        }
        if (statusFilter === "enabled" && !item.job.enabled) return false;
        if (statusFilter === "disabled" && item.job.enabled) return false;
        return true;
      }),
    [jobs, groupFilter, statusFilter],
  );

  const handleSaveJob = async (values: JobForm) => {
    const payload: JobForm = {
      ...values,
      id: editingId ?? undefined,
      credentialId:
        values.credentialId === "__NONE__" ? "" : values.credentialId,
    };
    if (editingId) {
      await jobsApi.update(editingId, payload);
      return "Job updated";
    }
    await jobsApi.create(payload);
    return cloning ? "Job cloned" : "Job created";
  };

  const handleDelete = useCallback(
    async (id: string) => {
      try {
        await jobsApi.delete(id);
        toast.success("Job deleted");
        await invalidate();
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [invalidate],
  );

  const toggleMutation = useMutation({
    mutationFn: (id: string) => jobsApi.toggle(id),
    onSuccess: () => void invalidate(),
    onError: (err) => toast.error(getErrorMessage(err)),
  });

  const runMutation = useMutation({
    mutationFn: (item: JobView) => jobsApi.run(item.job.id),
    onMutate: (item) => {
      setTrackedRuns((prev) => ({
        ...prev,
        [item.job.id]: {
          runId: null,
          jobName: item.job.name,
          startedAt: Date.now(),
        },
      }));
      toast.loading(`Running ${item.job.name}...`, { id: `run-${item.job.id}` });
    },
    onSuccess: (res, item) => {
      setTrackedRuns((prev) => {
        const current = prev[item.job.id];
        return {
          ...prev,
          [item.job.id]: {
            runId: res.runId,
            jobName: res.jobName || item.job.name,
            startedAt: current?.startedAt ?? Date.now(),
          },
        };
      });
      void queryClient.invalidateQueries({ queryKey: ["jobs"] });
    },
    onError: (err, item) => {
      setTrackedRuns((prev) => {
        const next = { ...prev };
        delete next[item.job.id];
        return next;
      });
      toast.error(getErrorMessage(err), { id: `run-${item.job.id}` });
    },
  });

  // Poll manually triggered runs until completion so fast and slow jobs both show live feedback
  useEffect(() => {
    const entries = Object.entries(trackedRuns).filter(
      (entry): entry is [string, TrackedRun & { runId: string }] =>
        Boolean(entry[1].runId) && !settledRunsRef.current.has(entry[1].runId!),
    );
    if (entries.length === 0) {
      return;
    }

    let cancelled = false;
    const timers: ReturnType<typeof setTimeout>[] = [];

    const clearTracked = (jobId: string) => {
      setTrackedRuns((prev) => {
        if (!(jobId in prev)) return prev;
        const next = { ...prev };
        delete next[jobId];
        return next;
      });
    };

    const pollOne = async (
      jobId: string,
      run: TrackedRun & { runId: string },
    ) => {
      if (cancelled || settledRunsRef.current.has(run.runId)) return;
      try {
        const detail = await logsApi.detail(run.runId);
        if (cancelled || settledRunsRef.current.has(run.runId)) return;

        const status = detail.execution.status;
        if (status === "RUNNING") {
          timers.push(setTimeout(() => void pollOne(jobId, run), 1_200));
          return;
        }

        settledRunsRef.current.add(run.runId);
        const remaining = Math.max(0, 600 - (Date.now() - run.startedAt));
        if (remaining > 0) {
          await new Promise<void>((resolve) => {
            timers.push(setTimeout(resolve, remaining));
          });
          if (cancelled) return;
        }

        clearTracked(jobId);
        void Promise.all([
          queryClient.invalidateQueries({ queryKey: ["jobs"] }),
          queryClient.invalidateQueries({ queryKey: ["dashboard"] }),
          queryClient.invalidateQueries({ queryKey: ["logs"] }),
        ]);

        const toastId = `run-${jobId}`;
        const action = {
          label: "View Log",
          onClick: () =>
            navigate(`/logs?open=${encodeURIComponent(run.runId)}`),
        };
        if (status === "SUCCEEDED") {
          toast.success(
            `${run.jobName} succeeded (${formatDuration(detail.execution.durationMs)})`,
            { id: toastId, action },
          );
        } else if (status === "SKIPPED") {
          toast.info(`${run.jobName} skipped`, {
            id: toastId,
            description: detail.execution.errorMessage || undefined,
            action,
          });
        } else {
          const verb = status === "TIMEOUT" ? "timed out" : "failed";
          toast.error(`${run.jobName} ${verb}`, {
            id: toastId,
            description: detail.execution.errorMessage || undefined,
            action,
          });
        }
      } catch {
        if (cancelled || settledRunsRef.current.has(run.runId)) return;
        if (Date.now() - run.startedAt > 15_000) {
          settledRunsRef.current.add(run.runId);
          clearTracked(jobId);
          toast.dismiss(`run-${jobId}`);
          return;
        }
        timers.push(setTimeout(() => void pollOne(jobId, run), 1_200));
      }
    };

    for (const [jobId, run] of entries) {
      timers.push(setTimeout(() => void pollOne(jobId, run), 500));
    }

    return () => {
      cancelled = true;
      for (const timer of timers) {
        clearTimeout(timer);
      }
    };
  }, [trackedRuns, navigate, queryClient]);

  const openCreate = () => {
    setEditingId(null);
    setCloning(false);
    form.reset({
      ...EMPTY_JOB,
      timezone:
        user?.timeZoneId ||
        Intl.DateTimeFormat().resolvedOptions().timeZone ||
        "UTC",
    });
    setCronPreview(null);
    setDialogOpen(true);
  };

  const openEdit = useCallback(
    async (item: JobView) => {
      try {
        const editForm = await jobsApi.getForm(item.job.id);
        setEditingId(item.job.id);
        setCloning(false);
        form.reset(mergeFormDefaults(EMPTY_JOB, editForm));
        setCronPreview(null);
        setDialogOpen(true);
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [form],
  );

  const openClone = useCallback(
    async (item: JobView) => {
      try {
        const editForm = await jobsApi.getForm(item.job.id);
        const merged = mergeFormDefaults(EMPTY_JOB, editForm);
        const existingNames = new Set(jobs.map((j) => j.job.name.trim()));
        setEditingId(null);
        setCloning(true);
        form.reset({
          ...merged,
          id: undefined,
          name: buildCloneName(merged.name || item.job.name, existingNames),
        });
        setCronPreview(null);
        setDialogOpen(true);
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [form, jobs],
  );

  // Auto-preview next 5 trigger times on modal open, cron change, preset click, or timezone change
  useEffect(() => {
    if (!dialogOpen || watchedScheduleType !== "CRON") {
      return;
    }
    const expr = (watchedCronExpr || "").trim();
    if (!expr) {
      setCronPreview(null);
      return;
    }
    let cancelled = false;
    const timer = setTimeout(() => {
      jobsApi
        .previewCron(expr, watchedTimezone)
        .then((res) => {
          if (!cancelled) setCronPreview(res);
        })
        .catch(() => {
          if (!cancelled) setCronPreview(null);
        });
    }, 350);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [dialogOpen, watchedScheduleType, watchedCronExpr, watchedTimezone]);

  const renderActions = useCallback(
    (item: JobView) => {
      const running = Boolean(item.running || trackedRuns[item.job.id]);
      return (
        <div className="flex items-center justify-end gap-1.5">
          {user?.isAdmin && (
            <ActionIconButton
              label={running ? "Running..." : "Run"}
              disabled={running}
              className={
                running
                  ? "text-blue-500 bg-blue-500/10 cursor-wait disabled:opacity-100"
                  : "hover:text-blue-500 hover:bg-blue-500/15"
              }
              onClick={() => runMutation.mutate(item)}
            >
              {running ? (
                <RefreshLinear size={16} className="animate-spin" />
              ) : (
                <PlayCircleBoldDuotone size={16} />
              )}
            </ActionIconButton>
          )}
          <ActionIconButton asChild label="Logs">
            <Link to={`/logs?jobId=${encodeURIComponent(item.job.id)}`}>
              <HistoryBoldDuotone size={16} />
            </Link>
          </ActionIconButton>
          {user?.isAdmin && (
            <>
              <ActionIconButton
                label="Clone"
                onClick={() => void openClone(item)}
              >
                <CopyBoldDuotone size={16} />
              </ActionIconButton>
              <ActionIconButton
                label="Edit"
                onClick={() => void openEdit(item)}
              >
                <PenBoldDuotone size={16} />
              </ActionIconButton>
              <ActionTooltip label="Delete">
                <ConfirmDialog
                  title="Delete Job"
                  message={`Delete "${item.job.name}" permanently?`}
                  variant="destructive"
                  confirmText="Delete"
                  cancelText="Cancel"
                  onClickYes={() => handleDelete(item.job.id)}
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
              </ActionTooltip>
            </>
          )}
        </div>
      );
    },
    [handleDelete, openClone, openEdit, runMutation, trackedRuns, user?.isAdmin],
  );

  const columns = useMemo<SimpleColumn<JobView>[]>(
    () => [
      {
        key: "name",
        header: "Job",
        sortValue: (item) => item.job.name,
        cell: (item) => {
          const running = Boolean(item.running || trackedRuns[item.job.id]);
          const runningRunId = trackedRuns[item.job.id]?.runId;
          return (
            <div className="flex flex-col gap-0.5 min-w-[180px]">
              <div className="flex items-center gap-2 flex-wrap">
                {running ? (
                  <span className="relative flex size-2 shrink-0">
                    <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-blue-500 opacity-75" />
                    <span className="relative inline-flex size-2 rounded-full bg-blue-500" />
                  </span>
                ) : (
                  <span
                    className={`size-2 rounded-full shrink-0 ${
                      item.job.enabled
                        ? "bg-emerald-500"
                        : "bg-muted-foreground/30"
                    }`}
                  />
                )}
                <span className="font-semibold text-sm truncate">
                  {item.job.name}
                </span>
                {item.job.executorType === "SSH_SHELL" && (
                  <StatusBadge tone="neutral">SSH</StatusBadge>
                )}
                {item.job.executionMode === "ASYNC_CALLBACK" && (
                  <StatusBadge tone="neutral">ASYNC</StatusBadge>
                )}
                {running && (
                  <Link
                    to={
                      runningRunId
                        ? `/logs?open=${encodeURIComponent(runningRunId)}`
                        : `/logs?jobId=${encodeURIComponent(item.job.id)}`
                    }
                    className="inline-flex hover:opacity-80 transition-opacity"
                    title="View running execution log"
                  >
                    <StatusBadge tone="blue" className="animate-pulse">
                      Running
                    </StatusBadge>
                  </Link>
                )}
                {item.job.consecutiveFailures > 0 && (
                  <StatusBadge tone="rose" className="tabular-nums">
                    Failed ×{item.job.consecutiveFailures}
                  </StatusBadge>
                )}
              </div>
              <span className="text-[11px] text-muted-foreground truncate max-w-[260px] pl-4">
                {item.targetSummary}
              </span>
            </div>
          );
        },
      },
      {
        key: "projectGroup",
        header: "Group",
        sortValue: (item) => item.job.projectGroup,
        cell: (item) => (
          <StatusBadge tone="neutral">{item.job.projectGroup}</StatusBadge>
        ),
      },
      {
        key: "scheduleSummary",
        header: "Schedule",
        cell: (item) => (
          <div className="flex flex-col text-xs">
            <code className="font-mono text-foreground/90">
              {item.scheduleSummary}
            </code>
            <span className="text-[11px] text-muted-foreground">
              {item.job.timezone}
            </span>
          </div>
        ),
      },
      {
        key: "nextRunAt",
        header: "Next Run",
        sortValue: (item) => item.job.nextRunAt ?? "",
        cell: (item) => (
          <span className="text-xs text-muted-foreground tabular-nums whitespace-nowrap">
            {item.job.enabled
              ? formatTime(item.job.nextRunAt)
              : "Disabled"}
          </span>
        ),
      },
      {
        key: "enabled",
        header: "Status",
        cell: (item) => {
          if (!user?.isAdmin) {
            return (
              <StatusBadge tone={item.job.enabled ? "emerald" : "neutral"}>
                {item.job.enabled ? "Enabled" : "Disabled"}
              </StatusBadge>
            );
          }
          return (
            <Switch
              checked={item.job.enabled}
              onCheckedChange={() => toggleMutation.mutate(item.job.id)}
            />
          );
        },
      },
      {
        key: "actions",
        header: "Actions",
        align: "right",
        cell: renderActions,
      },
    ],
    [formatTime, renderActions, toggleMutation, trackedRuns, user?.isAdmin],
  );

  const searchMatcher = useCallback(
    (item: JobView, term: string) =>
      item.job.name.toLowerCase().includes(term) ||
      item.job.projectGroup.toLowerCase().includes(term) ||
      item.targetSummary.toLowerCase().includes(term),
    [],
  );

  const timezoneOptions = useMemo(() => {
    const opts = timezones.map((tz) => ({
      label: tz.dictName,
      value: tz.dictCode,
    }));
    if (watchedTimezone && !opts.some((o) => o.value === watchedTimezone)) {
      opts.unshift({ label: watchedTimezone, value: watchedTimezone });
    }
    return opts;
  }, [timezones, watchedTimezone]);

  const credentialOptions = useMemo(() => {
    const isSsh = watchedExecutorType === "SSH_SHELL";
    const matching = credentials.filter((c) => {
      const isSshCred =
        c.authType === "SSH_PRIVATE_KEY" || c.authType === "SSH_PASSWORD";
      return isSsh ? isSshCred : !isSshCred;
    });
    const mapped = matching.map((c) => ({
      label: `${c.name} (${c.authType})`,
      value: c.id,
    }));
    if (isSsh) {
      return mapped.length > 0
        ? mapped
        : [{ label: "No SSH credentials configured", value: "__NONE__" }];
    }
    return [{ label: "None", value: "__NONE__" }, ...mapped];
  }, [credentials, watchedExecutorType]);

  return (
    <div className="space-y-4">
      {/* Page Header */}
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-black tracking-tight">
            Jobs
          </h1>
          <p className="text-xs text-muted-foreground mt-0.5">
            Orchestrate cron, fixed-rate, and HTTP callback jobs across project
            groups.
          </p>
        </div>
        {user?.isAdmin && (
          <Button
            size="sm"
            onClick={openCreate}
            className="gap-1.5 rounded-xl h-8 shrink-0"
          >
            <AddCircleLinear size={16} />
            New Job
          </Button>
        )}
      </div>

      {/* Simple Table */}
      <SimpleTable
        data={filteredData}
        columns={columns}
        rowKey={(item) => item.job.id}
        loading={isLoading}
        searchMatcher={searchMatcher}
        searchPlaceholder="Search jobs..."
        onRefresh={() => void refetch()}
        refreshing={isFetching}
        emptyText="No jobs configured yet."
        filters={
          <>
            {groups.length > 0 && (
              <Select value={groupFilter} onValueChange={setGroupFilter}>
                <SelectTrigger className="h-8 w-auto min-w-[120px] text-xs rounded-lg">
                  <SelectValue placeholder="All Groups" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="ALL">All Groups</SelectItem>
                  {groups.map((g) => (
                    <SelectItem key={g} value={g}>
                      {g}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
            <Select value={statusFilter} onValueChange={setStatusFilter}>
              <SelectTrigger className="h-8 w-auto min-w-[115px] text-xs rounded-lg">
                <SelectValue placeholder="All Statuses" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="ALL">All Statuses</SelectItem>
                <SelectItem value="enabled">Enabled</SelectItem>
                <SelectItem value="disabled">Disabled</SelectItem>
              </SelectContent>
            </Select>
          </>
        }
        renderMobileCard={(item) => {
          const running = Boolean(item.running || trackedRuns[item.job.id]);
          const runningRunId = trackedRuns[item.job.id]?.runId;
          return (
            <div className="space-y-2">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0 space-y-1">
                  <div className="flex items-center gap-1.5 flex-wrap">
                    {running ? (
                      <span className="relative flex size-2 shrink-0">
                        <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-blue-500 opacity-75" />
                        <span className="relative inline-flex size-2 rounded-full bg-blue-500" />
                      </span>
                    ) : (
                      <span
                        className={`size-2 rounded-full shrink-0 ${
                          item.job.enabled
                            ? "bg-emerald-500"
                            : "bg-muted-foreground/30"
                        }`}
                      />
                    )}
                    <span className="font-semibold text-sm truncate">
                      {item.job.name}
                    </span>
                    <StatusBadge tone="neutral">
                      {item.job.projectGroup}
                    </StatusBadge>
                    {item.job.executorType === "SSH_SHELL" && (
                      <StatusBadge tone="neutral">SSH</StatusBadge>
                    )}
                    {item.job.executionMode === "ASYNC_CALLBACK" && (
                      <StatusBadge tone="neutral">ASYNC</StatusBadge>
                    )}
                    {running && (
                      <Link
                        to={
                          runningRunId
                            ? `/logs?open=${encodeURIComponent(runningRunId)}`
                            : `/logs?jobId=${encodeURIComponent(item.job.id)}`
                        }
                        className="inline-flex hover:opacity-80 transition-opacity"
                        title="View running execution log"
                      >
                        <StatusBadge tone="blue" className="animate-pulse">
                          Running
                        </StatusBadge>
                      </Link>
                    )}
                    {item.job.consecutiveFailures > 0 && (
                      <StatusBadge tone="rose" className="tabular-nums">
                        Failed ×{item.job.consecutiveFailures}
                      </StatusBadge>
                    )}
                  </div>
                  <div className="text-[11px] text-muted-foreground truncate">
                    {item.targetSummary}
                  </div>
                </div>
                {user?.isAdmin && (
                  <Switch
                    checked={item.job.enabled}
                    onCheckedChange={() => toggleMutation.mutate(item.job.id)}
                  />
                )}
              </div>
              <div className="flex items-center justify-between text-[11px] text-muted-foreground">
                <code className="font-mono text-foreground/80">
                  {item.scheduleSummary}
                </code>
                <span className="tabular-nums">
                  {item.job.enabled
                    ? formatTime(item.job.nextRunAt)
                    : "Disabled"}
                </span>
              </div>
              <div className="pt-1.5 border-t border-border/40">
                {renderActions(item)}
              </div>
            </div>
          );
        }}
      />

      {/* Create / Edit / Clone Job Modal */}
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <FormDialog<JobForm>
          entityName="job"
          id={editingId}
          title={editingId ? "Edit Job" : cloning ? "Clone Job" : "New Job"}
          form={form}
          save={handleSaveJob}
          afterSave={(ok) => ok && void invalidate()}
          setOpen={setDialogOpen}
          size="xl"
          submitText={cloning ? "Create Copy" : "Save"}
          cancelText="Cancel"
          fieldLabels={{
            name: "Name",
            projectGroup: "Project Group",
            scheduleType: "Schedule Type",
            timezone: "IANA Timezone",
            cronExpr: "Cron Expression",
            intervalSec: "Interval (seconds)",
            onceRunAt: "One-time Trigger",
            httpUrl: "Target URL",
            httpHeadersText: "Headers",
            timeoutSec: "Timeout (sec)",
            maxRetries: "Max Retries",
            retryBackoffSec: "Retry Backoff (s)",
          }}
        >
          <div className="space-y-4 text-xs">
            {/* 1. Basic Info & Schedule */}
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <FormFieldInput
                control={form.control}
                name="name"
                label="Name"
                required
                inputClassName="h-8 text-xs"
              />
              <FormFieldInput
                control={form.control}
                name="projectGroup"
                label="Project Group"
                required
                inputClassName="h-8 text-xs"
              />
              <FormFieldSwitch
                control={form.control}
                name="enabled"
                label="Status"
                description={
                  form.watch("enabled")
                    ? "Enabled"
                    : "Disabled"
                }
              />
            </div>

            <div className="space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <FormFieldSelect
                  control={form.control}
                  name="scheduleType"
                  label="Schedule Type"
                  required
                  inputClassName="h-8 text-xs"
                  options={[
                    { label: "CRON (6-field)", value: "CRON" },
                    { label: "FIXED_RATE", value: "FIXED_RATE" },
                    { label: "ONCE", value: "ONCE" },
                  ]}
                />
                {timezoneOptions.length > 0 ? (
                  <FormFieldCombobox
                    control={form.control}
                    name="timezone"
                    label="IANA Timezone"
                    required
                    placeholder="Select timezone..."
                    options={timezoneOptions}
                  />
                ) : (
                  <FormFieldInput
                    control={form.control}
                    name="timezone"
                    label="IANA Timezone"
                    required
                    inputClassName="h-8 text-xs"
                  />
                )}
              </div>

              {watchedScheduleType === "CRON" && (
                <div className="space-y-2">
                  <div className="space-y-1">
                    <FormFieldInput
                      control={form.control}
                      name="cronExpr"
                      label="Cron Expression"
                      placeholder="0 0 17 * * MON-FRI"
                      required
                      inputClassName="h-8 text-xs font-mono"
                    />
                    <p className="text-[11px] text-muted-foreground">
                      Format: Spring 6-field Cron (
                      <code className="font-mono text-foreground/80">
                        sec min hour day month weekday
                      </code>
                      )
                    </p>
                  </div>
                  <div className="flex flex-wrap items-center gap-1 text-[11px]">
                    <span className="text-muted-foreground mr-1">Presets:</span>
                    {CRON_PRESETS.map((preset) => (
                      <Button
                        key={preset.expr}
                        type="button"
                        size="xs"
                        variant={
                          watchedCronExpr === preset.expr
                            ? "secondary"
                            : "ghost"
                        }
                        className="h-6 px-2 text-[11px] rounded-md"
                        onClick={() =>
                          form.setValue("cronExpr", preset.expr, {
                            shouldValidate: true,
                          })
                        }
                      >
                        {preset.label}
                      </Button>
                    ))}
                  </div>
                  <div className="rounded-lg bg-background/80 border border-border/40 p-2.5 text-[11px] min-h-10">
                    {!cronPreview ? (
                      <span className="text-muted-foreground">
                        Enter a Cron expression to preview trigger times...
                      </span>
                    ) : cronPreview.error ? (
                      <span className="text-rose-500">{cronPreview.error}</span>
                    ) : (
                      <div className="space-y-0.5 text-emerald-500 tabular-nums">
                        {cronPreview.nextRuns.map((ts) => (
                          <div key={ts}>• {ts}</div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              )}

              {watchedScheduleType === "FIXED_RATE" && (
                <FormFieldInput
                  control={form.control}
                  name="intervalSec"
                  label="Interval (seconds)"
                  type="number"
                  min={1}
                  required
                  value={String(form.watch("intervalSec") ?? "")}
                  formItemClassName="sm:w-60"
                  inputClassName="h-8 text-xs"
                />
              )}

              {watchedScheduleType === "ONCE" && (
                <FormFieldInput
                  control={form.control}
                  name="onceRunAt"
                  label="One-time Trigger (in selected timezone)"
                  type="datetime-local"
                  required
                  formItemClassName="sm:w-72"
                  inputClassName="h-8 text-xs"
                />
              )}
            </div>

            {/* 2. Executor Type & Target */}
            <div className="space-y-3">
              <FormFieldSelect
                control={form.control}
                name="executorType"
                label="Executor Type"
                required
                inputClassName="h-8 text-xs"
                formItemClassName="sm:w-72"
                options={[
                  { label: "HTTP — REST / Webhook Call", value: "HTTP" },
                  { label: "SSH Shell — Remote SSH Command", value: "SSH_SHELL" },
                ]}
              />

              {watchedExecutorType === "HTTP" ? (
                <>
                  <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
                    <FormFieldSelect
                      control={form.control}
                      name="httpMethod"
                      label="Method"
                      inputClassName="h-8 text-xs"
                      options={["POST", "GET", "PUT", "PATCH", "DELETE"].map((m) => ({
                        label: m,
                        value: m,
                      }))}
                    />
                    <FormFieldInput
                      control={form.control}
                      name="httpUrl"
                      label="Target URL"
                      type="url"
                      placeholder="https://api.example.com/internal/sync"
                      required
                      formItemClassName="sm:col-span-3"
                      inputClassName="h-8 text-xs"
                    />
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <FormField
                      control={form.control}
                      name="credentialId"
                      render={({ field }) => (
                        <FormItem className="space-y-1.5">
                          <div className="flex items-center justify-between gap-2">
                            <RequiredFormLabel>Auth Credential</RequiredFormLabel>
                            <Link
                              to="/credentials"
                              target="_blank"
                              className="text-[11px] text-foreground/80 hover:underline"
                            >
                              + New Credential
                            </Link>
                          </div>
                          <Select
                            value={field.value || "__NONE__"}
                            onValueChange={(v) =>
                              field.onChange(v === "__NONE__" ? "" : v)
                            }
                          >
                            <FormControl>
                              <SelectTrigger className="w-full h-8 text-xs">
                                <SelectValue />
                              </SelectTrigger>
                            </FormControl>
                            <SelectContent>
                              {credentialOptions.map((opt) => (
                                <SelectItem key={opt.value} value={opt.value}>
                                  {opt.label}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                        </FormItem>
                      )}
                    />
                    <FormFieldInput
                      control={form.control}
                      name="httpExpectedStatus"
                      label="Expected HTTP Status"
                      placeholder="200-299 (default) or 200,202"
                      inputClassName="h-8 text-xs"
                    />
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <FormFieldInput
                      control={form.control}
                      name="httpHeadersText"
                      label="Headers (Key: Value or JSON)"
                      type="textarea"
                      placeholder="Content-Type: application/json"
                      inputClassName="text-xs font-mono min-h-16"
                    />
                    <FormFieldInput
                      control={form.control}
                      name="httpBody"
                      label="Request Body"
                      type="textarea"
                      inputClassName="text-xs font-mono min-h-16"
                    />
                  </div>
                </>
              ) : (
                <>
                  <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
                    <FormFieldInput
                      control={form.control}
                      name="sshHost"
                      label="SSH Host"
                      placeholder="192.168.1.10 or server.example.com"
                      required
                      formItemClassName="sm:col-span-3"
                      inputClassName="h-8 text-xs font-mono"
                    />
                    <FormFieldInput
                      control={form.control}
                      name="sshPort"
                      label="Port"
                      type="number"
                      min={1}
                      value={String(form.watch("sshPort") ?? 22)}
                      inputClassName="h-8 text-xs font-mono"
                    />
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <FormField
                      control={form.control}
                      name="credentialId"
                      render={({ field }) => (
                        <FormItem className="space-y-1.5">
                          <div className="flex items-center justify-between gap-2">
                            <RequiredFormLabel required>
                              SSH Credential
                            </RequiredFormLabel>
                            <Link
                              to="/credentials"
                              target="_blank"
                              className="text-[11px] text-foreground/80 hover:underline"
                            >
                              + New SSH Credential
                            </Link>
                          </div>
                          <Select
                            value={field.value || "__NONE__"}
                            onValueChange={(v) =>
                              field.onChange(v === "__NONE__" ? "" : v)
                            }
                          >
                            <FormControl>
                              <SelectTrigger className="w-full h-8 text-xs">
                                <SelectValue placeholder="Select SSH credential" />
                              </SelectTrigger>
                            </FormControl>
                            <SelectContent>
                              {credentialOptions.map((opt) => (
                                <SelectItem
                                  key={opt.value}
                                  value={opt.value}
                                  disabled={opt.value === "__NONE__"}
                                >
                                  {opt.label}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                        </FormItem>
                      )}
                    />
                    <FormFieldInput
                      control={form.control}
                      name="sshWorkingDir"
                      label="Working Directory (optional)"
                      placeholder="/opt/scripts"
                      inputClassName="h-8 text-xs font-mono"
                    />
                  </div>

                  <FormField
                    control={form.control}
                    name="sshCommand"
                    render={({ field }) => {
                      const isScript = watchedSshCommandMode === "SCRIPT";
                      const lineCount = watchedSshCommand
                        ? watchedSshCommand.split("\n").length
                        : 0;
                      return (
                        <FormItem>
                          <div className="flex items-center justify-between gap-2">
                            <RequiredFormLabel required>
                              {isScript ? "Inline Script" : "Shell Command"}
                            </RequiredFormLabel>
                            <div
                              role="group"
                              aria-label="SSH input mode"
                              className="inline-flex items-center rounded-lg bg-muted/60 p-0.5 border border-border/60"
                            >
                              <button
                                type="button"
                                onClick={() =>
                                  form.setValue("sshCommandMode", "COMMAND", {
                                    shouldDirty: true,
                                  })
                                }
                                className={`px-2 py-0.5 rounded-md text-[11px] font-medium transition-colors ${
                                  !isScript
                                    ? "bg-background text-foreground shadow-xs"
                                    : "text-muted-foreground hover:text-foreground"
                                }`}
                              >
                                Path / Command
                              </button>
                              <button
                                type="button"
                                onClick={() =>
                                  form.setValue("sshCommandMode", "SCRIPT", {
                                    shouldDirty: true,
                                  })
                                }
                                className={`px-2 py-0.5 rounded-md text-[11px] font-medium transition-colors ${
                                  isScript
                                    ? "bg-background text-foreground shadow-xs"
                                    : "text-muted-foreground hover:text-foreground"
                                }`}
                              >
                                Inline Script
                              </button>
                            </div>
                          </div>

                          <FormControl>
                            {isScript ? (
                              <Textarea
                                value={field.value ?? ""}
                                onChange={field.onChange}
                                onBlur={field.onBlur}
                                name={field.name}
                                ref={field.ref}
                                spellCheck={false}
                                placeholder={
                                  "#!/usr/bin/env bash\nset -euo pipefail\n\n# Write multi-line shell script here..."
                                }
                                onKeyDown={(e) => {
                                  if (e.key === "Tab") {
                                    e.preventDefault();
                                    const el = e.currentTarget;
                                    const start = el.selectionStart;
                                    const end = el.selectionEnd;
                                    const val = el.value;
                                    const next =
                                      val.slice(0, start) +
                                      "  " +
                                      val.slice(end);
                                    field.onChange(next);
                                    requestAnimationFrame(() => {
                                      el.selectionStart = el.selectionEnd =
                                        start + 2;
                                    });
                                  }
                                }}
                                className="font-mono text-xs md:text-xs min-h-48 max-h-96 resize-y leading-snug whitespace-pre overflow-x-auto"
                              />
                            ) : (
                              <Input
                                value={field.value ?? ""}
                                onChange={field.onChange}
                                onBlur={field.onBlur}
                                name={field.name}
                                ref={field.ref}
                                placeholder="/opt/scripts/backup.sh"
                                className="h-8 text-xs md:text-xs font-mono"
                              />
                            )}
                          </FormControl>

                          {isScript && (
                            <div className="flex items-center justify-between text-[10px] text-muted-foreground pt-0.5">
                              <span>
                                Executed via{" "}
                                <code className="font-mono">bash -s</code> (or{" "}
                                <code className="font-mono">#!/bin/sh</code>{" "}
                                shebang). Tab inserts 2 spaces.
                              </span>
                              <span className="tabular-nums">
                                {lineCount}{" "}
                                {lineCount === 1 ? "line" : "lines"}
                              </span>
                            </div>
                          )}
                          <FormMessage />
                        </FormItem>
                      );
                    }}
                  />
                </>
              )}
            </div>

            {/* 3. Execution Mode, Retry & Concurrency */}
            <div className="space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                {watchedExecutorType === "HTTP" && (
                  <FormFieldSelect
                    control={form.control}
                    name="executionMode"
                    label="Execution Mode"
                    inputClassName="h-8 text-xs"
                    options={[
                      {
                        label: "SYNC — Wait for HTTP response",
                        value: "SYNC",
                      },
                      {
                        label: "ASYNC_CALLBACK — Wait for webhook callback",
                        value: "ASYNC_CALLBACK",
                      },
                    ]}
                  />
                )}
                <FormFieldSelect
                  control={form.control}
                  name="concurrencyPolicy"
                  label="Concurrency Policy"
                  inputClassName="h-8 text-xs"
                  options={[
                    {
                      label: "FORBID — Skip if still running",
                      value: "FORBID",
                    },
                    {
                      label: "ALLOW — Allow concurrent runs",
                      value: "ALLOW",
                    },
                  ]}
                />
              </div>

              {watchedExecutionMode === "ASYNC_CALLBACK" && (
                <div className="rounded-lg border border-blue-500/25 bg-blue-500/10 p-2.5 text-[11px] text-blue-600 dark:text-blue-400 leading-relaxed">
                  Scheduler injects{" "}
                  <code className="font-mono font-semibold">X-Job-Run-Id</code>,{" "}
                  <code className="font-mono font-semibold">
                    X-Job-Callback-Url
                  </code>
                  , and{" "}
                  <code className="font-mono font-semibold">
                    X-Job-Callback-Token
                  </code>{" "}
                  headers. The downstream service returns 2xx immediately and
                  POSTs completion status before Timeout expires.
                </div>
              )}

              <div className="grid grid-cols-3 gap-3">
                <FormFieldInput
                  control={form.control}
                  name="timeoutSec"
                  label="Timeout (sec)"
                  type="number"
                  min={1}
                  value={String(form.watch("timeoutSec") ?? "")}
                  inputClassName="h-8 text-xs"
                />
                <FormFieldInput
                  control={form.control}
                  name="maxRetries"
                  label="Max Retries"
                  type="number"
                  min={0}
                  value={String(form.watch("maxRetries") ?? "")}
                  inputClassName="h-8 text-xs"
                />
                <FormField
                  control={form.control}
                  name="retryBackoffSec"
                  render={({ field }) => (
                    <FormItem>
                      <div className="flex items-center gap-1">
                        <FormLabel className="text-xs">
                          Retry Backoff (s)
                        </FormLabel>
                        <ActionTooltip label="Initial wait before the first retry; doubles on each subsequent retry (e.g. 5s → 10s → 20s). Only applies when Max Retries > 0.">
                          <button
                            type="button"
                            tabIndex={-1}
                            aria-label="Retry Backoff info"
                            className="inline-flex items-center text-muted-foreground hover:text-foreground transition-colors"
                          >
                            <InfoCircleLinear size={13} />
                          </button>
                        </ActionTooltip>
                      </div>
                      <FormControl>
                        <Input
                          type="number"
                          min={1}
                          value={String(field.value ?? "")}
                          onChange={(e) => field.onChange(e.target.value)}
                          onBlur={field.onBlur}
                          name={field.name}
                          ref={field.ref}
                          className="h-8 text-xs"
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </div>
            </div>
          </div>
        </FormDialog>
      </Dialog>
    </div>
  );
}
