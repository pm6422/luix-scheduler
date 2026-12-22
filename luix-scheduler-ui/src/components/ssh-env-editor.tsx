import { useMemo, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ActionIconButton,
  Button,
  Input,
  Label,
  LoadingButton,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Switch,
  getErrorMessage,
} from "@luixtech/ui";
import {
  AddCircleLinear,
  BoltBoldDuotone,
  LockKeyholeBoldDuotone,
  TrashBin2BoldDuotone,
} from "solar-icon-set";
import { toast } from "sonner";
import {
  variablesApi,
  type SSHEnvBinding,
  type VariableView,
} from "@/lib/api";

const VAR_REF_REGEX = /\$\{?([A-Z_][A-Z0-9_]*)\b/g;

interface SshEnvEditorProps {
  value: SSHEnvBinding[];
  onChange: (next: SSHEnvBinding[]) => void;
  variables: VariableView[];
  scriptText: string;
  isAdmin: boolean;
}

export function SshEnvEditor({
  value,
  onChange,
  variables,
  scriptText,
  isAdmin,
}: SshEnvEditorProps) {
  const queryClient = useQueryClient();
  const [quickOpen, setQuickOpen] = useState(false);
  const [quickName, setQuickName] = useState("");
  const [quickValue, setQuickValue] = useState("");
  const [quickSecret, setQuickSecret] = useState(true);
  const [quickError, setQuickError] = useState<string | null>(null);

  const detectedUnbound = useMemo(() => {
    if (!scriptText || variables.length === 0) return [];
    const boundNames = new Set(value.map((b) => b.name.trim()));
    const byName = new Map(variables.map((v) => [v.name, v]));
    const found: VariableView[] = [];
    const seen = new Set<string>();
    const re = new RegExp(VAR_REF_REGEX.source, "g");
    let match: RegExpExecArray | null;
    while ((match = re.exec(scriptText)) !== null) {
      const name = match[1];
      if (boundNames.has(name) || seen.has(name)) continue;
      const hit = byName.get(name);
      if (hit) {
        seen.add(name);
        found.push(hit);
      }
    }
    return found;
  }, [scriptText, variables, value]);

  const quickCreateMutation = useMutation({
    mutationFn: () =>
      variablesApi.create({
        name: quickName.trim().toUpperCase(),
        isSecret: quickSecret,
        value: quickValue,
      }),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ["variables"] });
      onChange([
        ...value,
        {
          name: created.name,
          source: "VARIABLE",
          variableId: created.id,
        },
      ]);
      setQuickName("");
      setQuickValue("");
      setQuickSecret(true);
      setQuickError(null);
      setQuickOpen(false);
      toast.success(`Variable ${created.name} created and bound`);
    },
    onError: (err) => setQuickError(getErrorMessage(err)),
  });

  const handleBindDetected = () => {
    const additions: SSHEnvBinding[] = detectedUnbound.map((v) => ({
      name: v.name,
      source: "VARIABLE",
      variableId: v.id,
    }));
    onChange([...value, ...additions]);
  };

  const handleAddRow = () => {
    if (isAdmin && variables.length > 0) {
      const usedIds = new Set(
        value.filter((b) => b.source === "VARIABLE").map((b) => b.variableId),
      );
      const nextVar = variables.find((v) => !usedIds.has(v.id)) ?? variables[0];
      onChange([
        ...value,
        {
          name: value.some((b) => b.name === nextVar.name) ? "" : nextVar.name,
          source: "VARIABLE",
          variableId: nextVar.id,
        },
      ]);
      return;
    }
    onChange([
      ...value,
      {
        name: "",
        source: "INLINE",
        value: "",
      },
    ]);
  };

  const updateRow = (index: number, patch: Partial<SSHEnvBinding>) => {
    const next = value.map((item, idx) =>
      idx === index ? { ...item, ...patch } : item,
    );
    onChange(next);
  };

  const removeRow = (index: number) => {
    onChange(value.filter((_, idx) => idx !== index));
  };

  const handleQuickSave = () => {
    const normalizedName = quickName.trim().toUpperCase();
    if (!/^[A-Z_][A-Z0-9_]*$/.test(normalizedName)) {
      setQuickError(
        "Name must start with A-Z or _ and contain only A-Z, 0-9, and _",
      );
      return;
    }
    if (!quickValue) {
      setQuickError("Value is required");
      return;
    }
    setQuickError(null);
    quickCreateMutation.mutate();
  };

  return (
    <div className="space-y-2.5 rounded-xl border border-border/60 bg-muted/20 p-3">
      <div className="flex items-center justify-between gap-2 flex-wrap">
        <div className="text-xs font-semibold text-foreground">
          Environment Variables
          {value.length > 0 && (
            <span className="ml-1.5 text-[11px] font-normal text-muted-foreground tabular-nums">
              ({value.length})
            </span>
          )}
        </div>
        <div className="flex items-center gap-2">
          {isAdmin && (
            <button
              type="button"
              onClick={() => {
                setQuickError(null);
                setQuickOpen((prev) => !prev);
              }}
              className="text-[11px] text-foreground/80 hover:underline"
            >
              {quickOpen ? "Close" : "+ New Variable"}
            </button>
          )}
          <Button
            type="button"
            size="xs"
            variant="secondary"
            onClick={handleAddRow}
            className="h-7 px-2 gap-1 rounded-lg text-[11px]"
          >
            <AddCircleLinear size={14} />
            Add Env
          </Button>
        </div>
      </div>

      {detectedUnbound.length > 0 && (
        <div className="flex items-center justify-between gap-2 flex-wrap rounded-lg border border-blue-500/25 bg-blue-500/10 px-2.5 py-2 text-[11px]">
          <div className="flex items-center gap-1.5 min-w-0 text-blue-700 dark:text-blue-300">
            <BoltBoldDuotone size={14} />
            <span className="truncate">
              Detected:{" "}
              <code className="font-mono font-semibold">
                {detectedUnbound.map((v) => v.name).join(", ")}
              </code>
            </span>
          </div>
          <Button
            type="button"
            size="xs"
            variant="secondary"
            onClick={handleBindDetected}
            className="h-6 px-2 text-[11px] rounded-md shrink-0"
          >
            Bind All
          </Button>
        </div>
      )}

      {quickOpen && (
        <div className="space-y-2.5 rounded-lg border border-border/70 bg-card p-3">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
            <div className="space-y-1">
              <Label className="text-[11px]">Name</Label>
              <Input
                value={quickName}
                onChange={(e) => setQuickName(e.target.value)}
                onBlur={() => setQuickName((s) => s.trim().toUpperCase())}
                placeholder="GIT_BACKUP_TOKEN"
                className="h-8 text-xs font-mono uppercase"
              />
            </div>
            <div className="space-y-1">
              <Label className="text-[11px]">Value</Label>
              <Input
                type={quickSecret ? "password" : "text"}
                value={quickValue}
                onChange={(e) => setQuickValue(e.target.value)}
                placeholder="Enter value..."
                className="h-8 text-xs font-mono"
              />
            </div>
          </div>
          <div className="flex items-center justify-between gap-2 flex-wrap">
            <label className="flex items-center gap-2 text-[11px] text-muted-foreground cursor-pointer">
              <Switch
                checked={quickSecret}
                onCheckedChange={setQuickSecret}
              />
              <span>Secret (encrypted, masked &amp; redacted)</span>
            </label>
            <div className="flex items-center gap-1.5">
              <Button
                type="button"
                size="xs"
                variant="ghost"
                onClick={() => setQuickOpen(false)}
                className="h-7 px-2.5 text-[11px]"
              >
                Cancel
              </Button>
              <LoadingButton
                type="button"
                size="xs"
                loading={quickCreateMutation.isPending}
                onClick={handleQuickSave}
                className="h-7 px-2.5 text-[11px]"
              >
                Create &amp; Bind
              </LoadingButton>
            </div>
          </div>
          {quickError && (
            <p className="text-[11px] text-rose-500">{quickError}</p>
          )}
        </div>
      )}

      {value.length > 0 && (
        <div className="space-y-2">
          {value.map((binding, idx) => (
            <div
              key={idx}
              className="grid grid-cols-1 sm:grid-cols-[96px_1fr_1fr_auto] gap-2 items-center"
            >
              <Select
                value={binding.source}
                onValueChange={(nextSource) => {
                  if (nextSource === "VARIABLE") {
                    const first = variables[0];
                    updateRow(idx, {
                      source: "VARIABLE",
                      variableId: first?.id ?? "",
                      name: binding.name || first?.name || "",
                      value: undefined,
                    });
                  } else {
                    updateRow(idx, {
                      source: "INLINE",
                      variableId: undefined,
                      value: binding.value ?? "",
                    });
                  }
                }}
              >
                <SelectTrigger className="h-8 text-xs">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="VARIABLE" disabled={!isAdmin}>
                    Vault
                  </SelectItem>
                  <SelectItem value="INLINE">Plain</SelectItem>
                </SelectContent>
              </Select>

              <Input
                value={binding.name}
                onChange={(e) => updateRow(idx, { name: e.target.value })}
                placeholder="ENV_NAME"
                className="h-8 text-xs font-mono"
              />

              {binding.source === "VARIABLE" ? (
                <Select
                  value={binding.variableId || ""}
                  onValueChange={(nextId) => {
                    const prevVar = variables.find(
                      (v) => v.id === binding.variableId,
                    );
                    const nextVar = variables.find((v) => v.id === nextId);
                    const shouldAutoFillName =
                      !binding.name.trim() || binding.name === prevVar?.name;
                    updateRow(idx, {
                      variableId: nextId,
                      ...(shouldAutoFillName && nextVar
                        ? { name: nextVar.name }
                        : {}),
                    });
                  }}
                >
                  <SelectTrigger className="h-8 text-xs font-mono">
                    <SelectValue placeholder="Select variable..." />
                  </SelectTrigger>
                  <SelectContent>
                    {variables.length === 0 ? (
                      <SelectItem value="__EMPTY__" disabled>
                        No vault variables yet
                      </SelectItem>
                    ) : (
                      variables.map((v) => (
                        <SelectItem key={v.id} value={v.id}>
                          <span className="inline-flex items-center gap-1.5 font-mono text-xs">
                            {v.isSecret && (
                              <span className="text-amber-500 inline-flex shrink-0">
                                <LockKeyholeBoldDuotone size={12} />
                              </span>
                            )}
                            <span>{v.name}</span>
                            <span className="text-muted-foreground font-sans text-[10px]">
                              {v.isSecret ? "(Secret)" : "(Var)"}
                            </span>
                          </span>
                        </SelectItem>
                      ))
                    )}
                  </SelectContent>
                </Select>
              ) : (
                <Input
                  value={binding.value ?? ""}
                  onChange={(e) => updateRow(idx, { value: e.target.value })}
                  placeholder="Value"
                  className="h-8 text-xs font-mono"
                />
              )}

              <ActionIconButton
                label="Remove"
                className="justify-self-end hover:text-rose-500 hover:bg-rose-500/15"
                onClick={() => removeRow(idx)}
              >
                <TrashBin2BoldDuotone size={15} />
              </ActionIconButton>
            </div>
          ))}
        </div>
      )}

      <p className="text-[10px] text-muted-foreground leading-relaxed">
        Bound variables are injected via SSH stdin before execution (e.g.{" "}
        <code className="font-mono">$GIT_BACKUP_TOKEN</code>). Secret values are
        automatically redacted from logs and alerts.
      </p>
    </div>
  );
}
