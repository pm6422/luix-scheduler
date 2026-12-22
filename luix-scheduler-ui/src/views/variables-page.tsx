import { useCallback, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import {
  ActionIconButton,
  ActionTooltip,
  Button,
  ConfirmDialog,
  Dialog,
  FormDialog,
  FormFieldInput,
  FormFieldSwitch,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  SimpleTable,
  actionIconButtonClass,
  getErrorMessage,
  type SimpleColumn,
} from "@luixtech/ui";
import {
  AddCircleLinear,
  LockKeyholeBoldDuotone,
  PenBoldDuotone,
  TrashBin2BoldDuotone,
} from "solar-icon-set";
import { toast } from "sonner";
import { StatusBadge } from "@/components/status-badge";
import {
  variablesApi,
  type VariableForm,
  type VariableView,
} from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { mergeFormDefaults, variableFormSchema } from "@/lib/schemas";

const EMPTY_VAR: VariableForm = {
  name: "",
  isSecret: true,
  value: "",
  description: "",
  hasStoredValue: false,
};

export function VariablesPage() {
  const { formatTime } = useAuth();
  const queryClient = useQueryClient();

  const [typeFilter, setTypeFilter] = useState<"ALL" | "SECRET" | "PLAIN">("ALL");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingWasSecret, setEditingWasSecret] = useState(false);

  const form = useForm<VariableForm>({
    resolver: zodResolver(variableFormSchema) as any,
    defaultValues: EMPTY_VAR,
  });

  const watchedIsSecret = form.watch("isSecret");
  const watchedHasStoredValue = form.watch("hasStoredValue");

  const {
    data: variables = [],
    isLoading,
    isFetching,
    refetch,
  } = useQuery({
    queryKey: ["variables"],
    queryFn: variablesApi.list,
  });

  const filteredData = useMemo(() => {
    if (typeFilter === "SECRET") return variables.filter((v) => v.isSecret);
    if (typeFilter === "PLAIN") return variables.filter((v) => !v.isSecret);
    return variables;
  }, [variables, typeFilter]);

  const invalidate = useCallback(
    () => queryClient.invalidateQueries({ queryKey: ["variables"] }),
    [queryClient],
  );

  const handleSave = async (values: VariableForm) => {
    const payload: VariableForm = {
      ...values,
      name: values.name.trim().toUpperCase(),
    };
    if (editingId && editingWasSecret && !payload.isSecret && !payload.value) {
      form.setError("value", {
        message: "Enter a new value when changing a secret to a plain variable",
      });
      throw new Error(
        "Enter a new value when changing a secret to a plain variable",
      );
    }
    if (editingId) {
      await variablesApi.update(editingId, payload);
      return "Variable updated";
    }
    await variablesApi.create(payload);
    return "Variable created";
  };

  const handleDelete = useCallback(
    async (id: string) => {
      try {
        await variablesApi.delete(id);
        toast.success("Variable deleted");
        await invalidate();
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [invalidate],
  );

  const openCreate = () => {
    setEditingId(null);
    setEditingWasSecret(false);
    form.reset(EMPTY_VAR);
    setDialogOpen(true);
  };

  const openEdit = useCallback(
    async (v: VariableView) => {
      try {
        const editForm = await variablesApi.getForm(v.id);
        setEditingId(v.id);
        setEditingWasSecret(editForm.isSecret);
        form.reset(mergeFormDefaults(EMPTY_VAR, editForm));
        setDialogOpen(true);
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [form],
  );

  const renderActions = useCallback(
    (v: VariableView) => (
      <div className="flex items-center justify-end gap-1.5">
        <ActionIconButton label="Edit" onClick={() => void openEdit(v)}>
          <PenBoldDuotone size={16} />
        </ActionIconButton>
        <ActionTooltip label="Delete">
          <ConfirmDialog
            title="Delete Variable"
            message={`Delete variable "${v.name}" permanently?`}
            variant="destructive"
            confirmText="Delete"
            cancelText="Cancel"
            onClickYes={() => handleDelete(v.id)}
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
    [handleDelete, openEdit],
  );

  const columns = useMemo<SimpleColumn<VariableView>[]>(
    () => [
      {
        key: "name",
        header: "Name",
        sortValue: (v) => v.name,
        cell: (v) => (
          <div className="space-y-0.5">
            <div className="font-mono font-semibold text-xs text-foreground">
              {v.name}
            </div>
            {v.description && (
              <div className="text-[11px] text-muted-foreground line-clamp-1">
                {v.description}
              </div>
            )}
          </div>
        ),
      },
      {
        key: "type",
        header: "Type",
        sortValue: (v) => (v.isSecret ? 0 : 1),
        cell: (v) =>
          v.isSecret ? (
            <StatusBadge tone="amber">
              <LockKeyholeBoldDuotone size={11} />
              Secret
            </StatusBadge>
          ) : (
            <StatusBadge tone="neutral">Variable</StatusBadge>
          ),
      },
      {
        key: "value",
        header: "Value",
        cell: (v) => (
          <code className="font-mono text-xs text-muted-foreground break-all">
            {v.maskedValue}
          </code>
        ),
      },
      {
        key: "usageCount",
        header: "Jobs",
        align: "right",
        sortValue: (v) => v.usageCount,
        cell: (v) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {v.usageCount}
          </span>
        ),
      },
      {
        key: "updatedAt",
        header: "Updated At",
        sortValue: (v) => v.updatedAt,
        cell: (v) => (
          <span className="text-xs text-muted-foreground tabular-nums whitespace-nowrap">
            {formatTime(v.updatedAt)}
          </span>
        ),
      },
      {
        key: "actions",
        header: "Actions",
        align: "right",
        cell: renderActions,
      },
    ],
    [formatTime, renderActions],
  );

  const searchMatcher = useCallback(
    (v: VariableView, term: string) =>
      v.name.toLowerCase().includes(term) ||
      (v.description || "").toLowerCase().includes(term),
    [],
  );

  const switchingSecretToPlain =
    Boolean(editingId) && editingWasSecret && !watchedIsSecret;

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h2 className="text-sm font-bold tracking-tight">
            Variables &amp; Secrets
          </h2>
          <p className="text-xs text-muted-foreground mt-0.5">
            Store encrypted variables for SSH scripts and HTTP templates (
            <code className="font-mono">{"{{VAR_NAME}}"}</code>). Secrets are
            masked in the console and redacted from logs and alerts.
          </p>
        </div>
        <Button
          size="sm"
          onClick={openCreate}
          className="gap-1.5 rounded-xl h-8 shrink-0"
        >
          <AddCircleLinear size={16} />
          New Variable
        </Button>
      </div>

      <SimpleTable
        data={filteredData}
        columns={columns}
        rowKey={(v) => v.id}
        loading={isLoading}
        searchMatcher={searchMatcher}
        searchPlaceholder="Search variables..."
        onRefresh={() => void refetch()}
        refreshing={isFetching}
        emptyText="No variables configured yet."
        filters={
          <Select
            value={typeFilter}
            onValueChange={(v) =>
              setTypeFilter(v as "ALL" | "SECRET" | "PLAIN")
            }
          >
            <SelectTrigger className="h-8 w-auto min-w-[130px] text-xs rounded-lg">
              <SelectValue placeholder="All Types" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="ALL">All Types</SelectItem>
              <SelectItem value="SECRET">Secrets</SelectItem>
              <SelectItem value="PLAIN">Variables</SelectItem>
            </SelectContent>
          </Select>
        }
        renderMobileCard={(v) => (
          <div className="space-y-2">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-mono font-semibold text-xs truncate">
                {v.name}
              </span>
              {v.isSecret ? (
                <StatusBadge tone="amber">
                  <LockKeyholeBoldDuotone size={11} />
                  Secret
                </StatusBadge>
              ) : (
                <StatusBadge tone="neutral">Variable</StatusBadge>
              )}
            </div>
            {v.description && (
              <div className="text-[11px] text-muted-foreground">
                {v.description}
              </div>
            )}
            <code className="block font-mono text-xs text-muted-foreground break-all">
              {v.maskedValue}
            </code>
            <div className="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums">
              <span>{v.usageCount} jobs</span>
              <span>{formatTime(v.updatedAt)}</span>
            </div>
            <div className="pt-1.5 border-t border-border/40">
              {renderActions(v)}
            </div>
          </div>
        )}
      />

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <FormDialog<VariableForm>
          entityName="variable"
          id={editingId}
          title={editingId ? "Edit Variable" : "New Variable"}
          form={form}
          save={handleSave}
          afterSave={(ok) => ok && void invalidate()}
          setOpen={setDialogOpen}
          size="md"
          submitText={watchedIsSecret ? "Save Encrypted" : "Save Variable"}
          cancelText="Cancel"
          fieldLabels={{
            name: "Name",
            value: "Value",
            description: "Description",
          }}
        >
          <div className="space-y-3.5 text-xs">
            <FormFieldInput
              control={form.control}
              name="name"
              label="Name"
              placeholder="GIT_BACKUP_TOKEN"
              required
              inputClassName="h-8 text-xs font-mono uppercase"
            />

            <FormFieldSwitch
              control={form.control}
              name="isSecret"
              label="Secret"
              description="Mask in UI, never return plaintext, and redact from execution logs and alerts."
            />

            <FormFieldInput
              control={form.control}
              name="value"
              label="Value"
              type={watchedIsSecret ? "password" : "text"}
              required={!watchedHasStoredValue || switchingSecretToPlain}
              placeholder={
                watchedHasStoredValue && editingWasSecret && watchedIsSecret
                  ? "•••••••• (leave blank to keep stored secret)"
                  : switchingSecretToPlain
                    ? "Enter value to switch to plain variable"
                    : "Enter value..."
              }
              inputClassName="h-8 text-xs font-mono"
            />

            {switchingSecretToPlain && (
              <div className="rounded-lg border border-amber-500/25 bg-amber-500/10 p-2.5 text-[11px] text-amber-700 dark:text-amber-300 leading-relaxed">
                Switching a secret to a plain variable makes its value visible
                in the console and stops automatic log redaction.
              </div>
            )}

            <FormFieldInput
              control={form.control}
              name="description"
              label="Description (optional)"
              placeholder="Used by postgres backup script"
              inputClassName="h-8 text-xs"
            />
          </div>
        </FormDialog>
      </Dialog>
    </div>
  );
}
