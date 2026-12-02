import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import {
  Badge,
  Button,
  Checkbox,
  ConfirmDialog,
  Dialog,
  FormControl,
  FormDialog,
  FormField,
  FormFieldInput,
  FormFieldSwitch,
  FormItem,
  RequiredFormLabel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  SimpleTable,
  Switch,
  cn,
  getErrorMessage,
  type SimpleColumn,
} from "@luixtech/ui";
import {
  AddCircleBoldDuotone,
  CheckCircleBold,
  CheckCircleBoldDuotone,
  ClockCircleBoldDuotone,
  DangerCircleBoldDuotone,
  PenBoldDuotone,
  PlainBoldDuotone,
  TrashBin2BoldDuotone,
} from "solar-icon-set";
import { toast } from "sonner";
import {
  alertsApi,
  jobsApi,
  type AlertChannelForm,
  type AlertChannelView,
} from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { alertFormSchema, mergeFormDefaults } from "@/lib/schemas";
import {
  ActionIconButton,
  ActionTooltip,
  actionIconButtonClass,
} from "@luixtech/ui";

const EMPTY_ALERT: AlertChannelForm = {
  name: "",
  enabled: true,
  failThreshold: 1,
  serverUrl: "https://ntfy.sh",
  topic: "",
  token: "",
  clearToken: false,
  priority: 4,
  notifyFailed: true,
  notifyTimeout: true,
  notifyRecovered: false,
  projectGroupsText: "",
};

export function AlertsPage() {
  const { user, formatTime } = useAuth();
  const queryClient = useQueryClient();

  const [statusFilter, setStatusFilter] = useState("ALL");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);

  const form = useForm<AlertChannelForm>({
    resolver: zodResolver(alertFormSchema) as any,
    defaultValues: EMPTY_ALERT,
  });

  const watchedHasStoredToken = form.watch("hasStoredToken");
  const watchedClearToken = form.watch("clearToken");
  const watchedProjectGroupsText = form.watch("projectGroupsText");

  const {
    data: channels = [],
    isLoading,
    isFetching,
    refetch,
  } = useQuery({
    queryKey: ["alerts"],
    queryFn: alertsApi.list,
  });

  const { data: existingGroups = [] } = useQuery({
    queryKey: ["jobs", "groups"],
    queryFn: jobsApi.groups,
  });

  const invalidate = useCallback(
    () => queryClient.invalidateQueries({ queryKey: ["alerts"] }),
    [queryClient],
  );

  const filteredData = useMemo(
    () =>
      channels.filter((c) => {
        if (statusFilter === "enabled" && !c.enabled) return false;
        if (statusFilter === "disabled" && c.enabled) return false;
        return true;
      }),
    [channels, statusFilter],
  );

  const handleSaveAlert = async (values: AlertChannelForm) => {
    if (editingId) {
      await alertsApi.update(editingId, values);
      return "Alert channel updated";
    }
    await alertsApi.create(values);
    return "Alert channel created";
  };

  const handleDelete = useCallback(
    async (id: string) => {
      try {
        await alertsApi.delete(id);
        toast.success("Alert channel deleted");
        await invalidate();
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [invalidate],
  );

  const toggleMutation = useMutation({
    mutationFn: (id: string) => alertsApi.toggle(id),
    onSuccess: () => void invalidate(),
    onError: (err) => toast.error(getErrorMessage(err)),
  });

  const testMutation = useMutation({
    mutationFn: (id: string) => alertsApi.test(id),
    onSuccess: (res) =>
      res.success ? toast.success(res.message) : toast.error(res.message),
    onError: (err) => toast.error(getErrorMessage(err)),
  });

  const openCreate = () => {
    setEditingId(null);
    form.reset(EMPTY_ALERT);
    setDialogOpen(true);
  };

  const openEdit = useCallback(
    async (c: AlertChannelView) => {
      try {
        const f = await alertsApi.getForm(c.id);
        setEditingId(c.id);
        form.reset(mergeFormDefaults(EMPTY_ALERT, f));
        setDialogOpen(true);
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [form],
  );

  const eventCards = [
    {
      key: "notifyFailed" as const,
      code: "Failed",
      desc: "On execution error",
      icon: DangerCircleBoldDuotone,
      activeCard:
        "border-rose-500/45 bg-rose-500/[0.06] ring-1 ring-rose-500/20 dark:bg-rose-500/[0.10]",
      activeIcon: "bg-rose-500/15 text-rose-500",
      activeCheck: "text-rose-500",
    },
    {
      key: "notifyTimeout" as const,
      code: "Timeout",
      desc: "Run or callback timeout",
      icon: ClockCircleBoldDuotone,
      activeCard:
        "border-amber-500/45 bg-amber-500/[0.06] ring-1 ring-amber-500/20 dark:bg-amber-500/[0.10]",
      activeIcon: "bg-amber-500/15 text-amber-500",
      activeCheck: "text-amber-500",
    },
    {
      key: "notifyRecovered" as const,
      code: "Recovered",
      desc: "Healthy after failure",
      icon: CheckCircleBoldDuotone,
      activeCard:
        "border-emerald-500/45 bg-emerald-500/[0.06] ring-1 ring-emerald-500/20 dark:bg-emerald-500/[0.10]",
      activeIcon: "bg-emerald-500/15 text-emerald-500",
      activeCheck: "text-emerald-500",
    },
  ];

  const renderActions = useCallback(
    (c: AlertChannelView) => (
      <div className="flex items-center justify-end gap-1.5">
        <ActionIconButton
          label="Test"
          className="hover:text-blue-500 hover:bg-blue-500/15"
          onClick={() => testMutation.mutate(c.id)}
        >
          <PlainBoldDuotone size={16} />
        </ActionIconButton>
        <ActionIconButton
          label="Edit"
          onClick={() => void openEdit(c)}
        >
          <PenBoldDuotone size={16} />
        </ActionIconButton>
        <ActionTooltip label="Delete">
          <ConfirmDialog
            title="Delete Alert Channel"
            message={`Delete alert channel "${c.name}" permanently?`}
            variant="destructive"
            confirmText="Delete"
            cancelText="Cancel"
            onClickYes={() => handleDelete(c.id)}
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
      </div>
    ),
    [handleDelete, openEdit, testMutation],
  );

  const columns = useMemo<SimpleColumn<AlertChannelView>[]>(
    () => [
      {
        key: "name",
        header: "Channel",
        sortValue: (c) => c.name,
        cell: (c) => (
          <div className="flex items-center gap-2 min-w-[140px]">
            <span
              className={`size-2 rounded-full shrink-0 ${
                c.enabled ? "bg-emerald-500" : "bg-muted-foreground/30"
              }`}
            />
            <span className="font-semibold text-sm">{c.name}</span>
            <Badge variant="secondary" className="text-[10px]">
              NTFY
            </Badge>
          </div>
        ),
      },
      {
        key: "notifyEvents",
        header: "Events",
        cell: (c) => (
          <div className="flex flex-wrap gap-1">
            {c.notifyEvents.map((ev) => (
              <Badge
                key={ev}
                className={
                  ev === "FAILED"
                    ? "bg-rose-500/15 text-rose-500 border-0 text-[10px] font-bold"
                    : ev === "TIMEOUT"
                      ? "bg-amber-500/15 text-amber-500 border-0 text-[10px] font-bold"
                      : "bg-emerald-500/15 text-emerald-500 border-0 text-[10px] font-bold"
                }
              >
                {ev}
              </Badge>
            ))}
          </div>
        ),
      },
      {
        key: "topic",
        header: "Endpoint",
        cell: (c) => (
          <span className="text-xs text-muted-foreground break-all">
            {c.serverUrl}/{c.topic}
          </span>
        ),
      },
      {
        key: "failThreshold",
        header: "Rule",
        sortValue: (c) => c.failThreshold,
        cell: (c) => (
          <span className="text-xs text-muted-foreground tabular-nums whitespace-nowrap">
            ≥ {c.failThreshold} · P{c.priority}
          </span>
        ),
      },
      {
        key: "updatedAt",
        header: "Updated At",
        sortValue: (c) => c.updatedAt,
        cell: (c) => (
          <span className="text-xs text-muted-foreground tabular-nums whitespace-nowrap">
            {formatTime(c.updatedAt)}
          </span>
        ),
      },
      {
        key: "enabled",
        header: "Status",
        cell: (c) => {
          if (!user?.isAdmin) {
            return (
              <Badge
                className={
                  c.enabled
                    ? "bg-emerald-500/15 text-emerald-500 border-0 text-[10px] font-bold"
                    : "bg-muted text-muted-foreground border-0 text-[10px] font-bold"
                }
              >
                {c.enabled ? "Enabled" : "Disabled"}
              </Badge>
            );
          }
          return (
            <Switch
              checked={c.enabled}
              onCheckedChange={() => toggleMutation.mutate(c.id)}
            />
          );
        },
      },
      ...(user?.isAdmin
        ? [
            {
              key: "actions",
              header: "Actions",
              align: "right" as const,
              cell: renderActions,
            },
          ]
        : []),
    ],
    [formatTime, renderActions, toggleMutation, user?.isAdmin],
  );

  const searchMatcher = useCallback(
    (c: AlertChannelView, term: string) =>
      c.name.toLowerCase().includes(term) ||
      c.topic.toLowerCase().includes(term) ||
      c.serverUrl.toLowerCase().includes(term),
    [],
  );

  return (
    <div className="space-y-4">
      {/* Page Header */}
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-black tracking-tight">
            Alerts
          </h1>
          <p className="text-xs text-muted-foreground mt-0.5">
            Configure Ntfy notification channels, failure thresholds, and
            recovery alerts.
          </p>
        </div>
        {user?.isAdmin && (
          <Button
            size="sm"
            onClick={openCreate}
            className="gap-1.5 rounded-xl h-8 shrink-0"
          >
            <AddCircleBoldDuotone size={16} />
            New Alert Channel
          </Button>
        )}
      </div>

      {/* Simple Table */}
      <SimpleTable
        data={filteredData}
        columns={columns}
        rowKey={(c) => c.id}
        loading={isLoading}
        searchMatcher={searchMatcher}
        searchPlaceholder="Search alert channels..."
        onRefresh={() => void refetch()}
        refreshing={isFetching}
        emptyText="No alert channels configured yet."
        filters={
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
        }
        renderMobileCard={(c) => (
          <div className="space-y-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0 space-y-1">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <span
                    className={`size-2 rounded-full shrink-0 ${
                      c.enabled ? "bg-emerald-500" : "bg-muted-foreground/30"
                    }`}
                  />
                  <span className="font-semibold text-sm truncate">
                    {c.name}
                  </span>
                  <Badge variant="secondary" className="text-[10px]">
                    NTFY
                  </Badge>
                </div>
                <div className="flex flex-wrap gap-1">
                  {c.notifyEvents.map((ev) => (
                    <Badge
                      key={ev}
                      className={
                        ev === "FAILED"
                          ? "bg-rose-500/15 text-rose-500 border-0 text-[10px] font-bold"
                          : ev === "TIMEOUT"
                            ? "bg-amber-500/15 text-amber-500 border-0 text-[10px] font-bold"
                            : "bg-emerald-500/15 text-emerald-500 border-0 text-[10px] font-bold"
                      }
                    >
                      {ev}
                    </Badge>
                  ))}
                </div>
              </div>
              {user?.isAdmin && (
                <Switch
                  checked={c.enabled}
                  onCheckedChange={() => toggleMutation.mutate(c.id)}
                />
              )}
            </div>
            <div className="text-xs text-muted-foreground break-all">
              {c.serverUrl}/{c.topic}
            </div>
            <div className="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums">
              <span>
                ≥ {c.failThreshold} · P{c.priority}
              </span>
              <span>{formatTime(c.updatedAt)}</span>
            </div>
            {user?.isAdmin && (
              <div className="pt-1.5 border-t border-border/40">
                {renderActions(c)}
              </div>
            )}
          </div>
        )}
      />

      {/* Create / Edit Modal */}
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <FormDialog<AlertChannelForm>
          entityName="alert channel"
          id={editingId}
          title={editingId ? "Edit Alert Channel" : "New Alert Channel"}
          form={form}
          save={handleSaveAlert}
          afterSave={(ok) => ok && void invalidate()}
          setOpen={setDialogOpen}
          size="md"
          submitText="Save Encrypted"
          cancelText="Cancel"
          fieldLabels={{
            name: "Channel Name",
            serverUrl: "Ntfy Server URL",
            topic: "Topic",
            notifyFailed: "Events",
            failThreshold: "Failure Threshold",
            priority: "Priority",
          }}
        >
          <div className="space-y-4 text-xs">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <FormFieldInput
                control={form.control}
                name="name"
                label="Channel Name"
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

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <FormFieldInput
                control={form.control}
                name="serverUrl"
                label="Ntfy Server URL"
                type="url"
                required
                inputClassName="h-8 text-xs"
              />
              <FormFieldInput
                control={form.control}
                name="topic"
                label="Topic"
                required
                inputClassName="h-8 text-xs"
              />
              <div className="sm:col-span-2 space-y-1">
                <FormFieldInput
                  control={form.control}
                  name="token"
                  label="Access Token"
                  type="password"
                  disabled={Boolean(watchedClearToken)}
                  placeholder={
                    watchedHasStoredToken
                      ? "•••••••• (leave blank to keep)"
                      : ""
                  }
                  inputClassName="h-8 text-xs"
                />
                {watchedHasStoredToken && (
                  <label className="inline-flex items-center gap-2 pt-1 text-[11px] text-muted-foreground cursor-pointer select-none">
                    <Checkbox
                      checked={Boolean(watchedClearToken)}
                      onCheckedChange={(v) => {
                        const next = Boolean(v);
                        form.setValue("clearToken", next);
                        if (next) form.setValue("token", "");
                      }}
                    />
                    Clear stored access token
                  </label>
                )}
              </div>
            </div>

            {/* 3-Column Selectable Event Cards */}
            <FormField
              control={form.control}
              name="notifyFailed"
              render={() => (
                <FormItem className="space-y-2">
                  <RequiredFormLabel required>
                    Select events to notify
                  </RequiredFormLabel>
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 pt-0.5">
                    {eventCards.map((ev) => {
                      const Icon = ev.icon;
                      const checked = form.watch(ev.key);
                      return (
                        <button
                          key={ev.key}
                          type="button"
                          onClick={() => {
                            form.setValue(ev.key, !checked, {
                              shouldValidate: true,
                            });
                            void form.trigger("notifyFailed");
                          }}
                          className={cn(
                            "group relative flex items-start gap-2.5 rounded-xl border px-3 py-2.5 text-left transition-all duration-200 hover:scale-[1.01] active:scale-[0.98]",
                            checked
                              ? ev.activeCard
                              : "border-border/50 bg-muted/15 hover:border-border hover:bg-muted/30",
                          )}
                        >
                          <span
                            className={cn(
                              "absolute -top-1.5 -right-1.5 z-10 flex size-4.5 items-center justify-center rounded-full bg-background ring-2 ring-background shadow-xs transition-all duration-200",
                              checked
                                ? `scale-100 opacity-100 ${ev.activeCheck}`
                                : "pointer-events-none scale-0 opacity-0",
                            )}
                          >
                            <CheckCircleBold size={16} />
                          </span>

                          <span
                            className={cn(
                              "size-7 rounded-lg inline-flex items-center justify-center shrink-0 mt-0.5 transition-colors",
                              checked
                                ? ev.activeIcon
                                : "bg-muted/70 text-muted-foreground group-hover:text-foreground",
                            )}
                          >
                            <Icon size={16} />
                          </span>

                          <div className="min-w-0 flex-1 space-y-0.5">
                            <div
                              className={cn(
                                "text-xs font-bold tracking-tight transition-colors",
                                checked
                                  ? "text-foreground"
                                  : "text-muted-foreground group-hover:text-foreground",
                              )}
                            >
                              {ev.code}
                            </div>
                            <div className="text-[10.5px] leading-snug text-muted-foreground">
                              {ev.desc}
                            </div>
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </FormItem>
              )}
            />

            <div className="space-y-1">
              <FormFieldInput
                control={form.control}
                name="projectGroupsText"
                label="Watched Project Groups"
                placeholder="Leave blank for all groups"
                inputClassName="h-8 text-xs"
              />
              {existingGroups.length > 0 && (
                <div className="flex flex-wrap gap-1 pt-1">
                  {existingGroups.map((g) => (
                    <Button
                      key={g}
                      type="button"
                      size="xs"
                      variant="ghost"
                      className="h-6 text-[11px]"
                      onClick={() => {
                        const arr = (watchedProjectGroupsText || "")
                          .split(/[,，\s]+/)
                          .filter(Boolean);
                        if (!arr.includes(g)) {
                          arr.push(g);
                          form.setValue("projectGroupsText", arr.join(", "));
                        }
                      }}
                    >
                      + {g}
                    </Button>
                  ))}
                </div>
              )}
            </div>

            <div className="grid grid-cols-2 gap-3">
              <FormFieldInput
                control={form.control}
                name="failThreshold"
                label="Failure Threshold"
                type="number"
                min={1}
                required
                value={String(form.watch("failThreshold") ?? "")}
                inputClassName="h-8 text-xs"
              />
              <FormField
                control={form.control}
                name="priority"
                render={({ field }) => (
                  <FormItem>
                    <RequiredFormLabel>Priority</RequiredFormLabel>
                    <Select
                      value={String(field.value)}
                      onValueChange={(v) => field.onChange(Number(v))}
                    >
                      <FormControl>
                        <SelectTrigger className="w-full h-8 text-xs">
                          <SelectValue />
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        <SelectItem value="5">5 - Urgent</SelectItem>
                        <SelectItem value="4">4 - High</SelectItem>
                        <SelectItem value="3">3 - Default</SelectItem>
                        <SelectItem value="2">2 - Low</SelectItem>
                        <SelectItem value="1">1 - Min</SelectItem>
                      </SelectContent>
                    </Select>
                  </FormItem>
                )}
              />
            </div>
          </div>
        </FormDialog>
      </Dialog>
    </div>
  );
}
