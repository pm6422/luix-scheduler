import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import {
  Badge,
  BaseDialog,
  Button,
  ConfirmDialog,
  Dialog,
  FormDialog,
  FormFieldInput,
  FormFieldSelect,
  Input,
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
  AddCircleBoldDuotone,
  PenBoldDuotone,
  PlugCircleBoldDuotone,
  TrashBin2BoldDuotone,
} from "solar-icon-set";
import { toast } from "sonner";
import {
  credentialsApi,
  type CredentialForm,
  type CredentialView,
} from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { credentialFormSchema, mergeFormDefaults } from "@/lib/schemas";
import {
  ActionIconButton,
  ActionTooltip,
  actionIconButtonClass,
} from "@luixtech/ui";
import {
  AuthTypeExplainBox,
  AuthTypeSelectionGuide,
} from "@/components/credential-auth-guide";

const AUTH_TYPES = [
  "NONE",
  "API_KEY",
  "BEARER_TOKEN",
  "BASIC_AUTH",
  "OAUTH2_CLIENT_CREDENTIALS",
  "HMAC_SHA256",
  "SSH_PRIVATE_KEY",
  "SSH_PASSWORD",
] as const;

const EMPTY_CRED: CredentialForm = {
  name: "",
  authType: "API_KEY",
  description: "",
  headerName: "X-API-Key",
  apiKey: "",
  token: "",
  username: "",
  password: "",
  secret: "",
  tokenUrl: "",
  clientId: "",
  clientSecret: "",
  scope: "",
  resource: "",
  privateKey: "",
  passphrase: "",
  hostKeyFingerprint: "",
};

export function CredentialsPage() {
  const { formatTime } = useAuth();
  const queryClient = useQueryClient();

  const [authTypeFilter, setAuthTypeFilter] = useState<string>("ALL");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);

  const form = useForm<CredentialForm>({
    resolver: zodResolver(credentialFormSchema) as any,
    defaultValues: EMPTY_CRED,
  });

  const watchedAuthType = form.watch("authType");
  const watchedHeaderName = form.watch("headerName");
  const watchedHasStoredSecret = form.watch("hasStoredSecret");

  const [testTarget, setTestTarget] = useState<CredentialView | null>(null);
  const [testUrl, setTestUrl] = useState("");
  const [testUrlError, setTestUrlError] = useState<string | null>(null);
  const [activeTestMode, setActiveTestMode] = useState<
    "verify" | "connect" | null
  >(null);
  const [testResult, setTestResult] = useState<{
    mode: "verify" | "connect";
    success: boolean;
    message: string;
  } | null>(null);

  const {
    data: credentials = [],
    isLoading,
    isFetching,
    refetch,
  } = useQuery({
    queryKey: ["credentials"],
    queryFn: credentialsApi.list,
  });

  const filteredData = useMemo(
    () =>
      authTypeFilter === "ALL"
        ? credentials
        : credentials.filter((c) => c.authType === authTypeFilter),
    [credentials, authTypeFilter],
  );

  const invalidate = useCallback(
    () => queryClient.invalidateQueries({ queryKey: ["credentials"] }),
    [queryClient],
  );

  const handleSaveCredential = async (values: CredentialForm) => {
    if (editingId) {
      await credentialsApi.update(editingId, values);
      return "Credential updated";
    }
    await credentialsApi.create(values);
    return "Credential created";
  };

  const handleDelete = useCallback(
    async (id: string) => {
      try {
        await credentialsApi.delete(id);
        toast.success("Credential deleted");
        await invalidate();
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [invalidate],
  );

  const testMutation = useMutation({
    mutationFn: (mode: "verify" | "connect") => {
      setActiveTestMode(mode);
      return credentialsApi.test(
        testTarget!.id,
        mode === "connect" ? testUrl.trim() || undefined : undefined,
      );
    },
    onSuccess: (res, mode) => setTestResult({ mode, ...res }),
    onError: (err, mode) =>
      setTestResult({ mode, success: false, message: getErrorMessage(err) }),
    onSettled: () => setActiveTestMode(null),
  });

  const openCreate = () => {
    setEditingId(null);
    form.reset(EMPTY_CRED);
    setDialogOpen(true);
  };

  const openEdit = useCallback(
    async (c: CredentialView) => {
      try {
        const f = await credentialsApi.getForm(c.id);
        setEditingId(c.id);
        form.reset(mergeFormDefaults(EMPTY_CRED, f));
        setDialogOpen(true);
      } catch (err) {
        toast.error(getErrorMessage(err));
      }
    },
    [form],
  );

  const renderActions = useCallback(
    (c: CredentialView) => (
      <div className="flex items-center justify-end gap-1.5">
        <ActionIconButton
          label="Test"
          className="hover:text-emerald-500 hover:bg-emerald-500/15"
          onClick={() => {
            setTestTarget(c);
            setTestUrl("");
            setTestUrlError(null);
            setTestResult(null);
          }}
        >
          <PlugCircleBoldDuotone size={16} />
        </ActionIconButton>
        <ActionIconButton
          label="Edit"
          onClick={() => void openEdit(c)}
        >
          <PenBoldDuotone size={16} />
        </ActionIconButton>
        <ActionTooltip label="Delete">
          <ConfirmDialog
            title="Delete Credential"
            message={`Delete credential "${c.name}" permanently?`}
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
    [handleDelete, openEdit],
  );

  const columns = useMemo<SimpleColumn<CredentialView>[]>(
    () => [
      {
        key: "name",
        header: "Name",
        sortValue: (c) => c.name,
        cell: (c) => <span className="font-semibold text-sm">{c.name}</span>,
      },
      {
        key: "authType",
        header: "Auth Type",
        sortValue: (c) => c.authType,
        cell: (c) => (
          <Badge variant="outline" className="text-[10px] font-semibold">
            {c.authType}
          </Badge>
        ),
      },
      {
        key: "maskedSummary",
        header: "Secret Summary",
        cell: (c) => (
          <code className="font-mono text-xs text-muted-foreground break-all">
            {c.maskedSummary}
          </code>
        ),
      },
      {
        key: "usageCount",
        header: "Jobs",
        align: "right",
        sortValue: (c) => c.usageCount,
        cell: (c) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {c.usageCount}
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
        key: "actions",
        header: "Actions",
        align: "right",
        cell: renderActions,
      },
    ],
    [formatTime, renderActions],
  );

  const searchMatcher = useCallback(
    (c: CredentialView, term: string) =>
      c.name.toLowerCase().includes(term) ||
      c.authType.toLowerCase().includes(term) ||
      c.maskedSummary.toLowerCase().includes(term),
    [],
  );

  return (
    <div className="space-y-4">
      {/* Page Header */}
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-black tracking-tight">
            Credentials
          </h1>
          <p className="text-xs text-muted-foreground mt-0.5">
            Manage AES-256-GCM encrypted downstream authentication credentials.
          </p>
        </div>
        <Button
          size="sm"
          onClick={openCreate}
          className="gap-1.5 rounded-xl h-8 shrink-0"
        >
          <AddCircleBoldDuotone size={16} />
          New Credential
        </Button>
      </div>

      {/* Simple Table */}
      <SimpleTable
        data={filteredData}
        columns={columns}
        rowKey={(c) => c.id}
        loading={isLoading}
        searchMatcher={searchMatcher}
        searchPlaceholder="Search credentials..."
        onRefresh={() => void refetch()}
        refreshing={isFetching}
        emptyText="No credentials configured yet."
        filters={
          <Select value={authTypeFilter} onValueChange={setAuthTypeFilter}>
            <SelectTrigger className="h-8 w-auto min-w-[140px] text-xs rounded-lg">
              <SelectValue placeholder="All Auth Types" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="ALL">All Auth Types</SelectItem>
              {AUTH_TYPES.map((type) => (
                <SelectItem key={type} value={type}>
                  {type}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        }
        renderMobileCard={(c) => (
          <div className="space-y-2">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-semibold text-sm truncate">{c.name}</span>
              <Badge variant="outline" className="text-[10px] font-semibold">
                {c.authType}
              </Badge>
            </div>
            <code className="block font-mono text-xs text-muted-foreground break-all">
              {c.maskedSummary}
            </code>
            <div className="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums">
              <span>{c.usageCount} jobs</span>
              <span>{formatTime(c.updatedAt)}</span>
            </div>
            <div className="pt-1.5 border-t border-border/40">
              {renderActions(c)}
            </div>
          </div>
        )}
      />

      {/* Authentication Type Selection Guide */}
      <AuthTypeSelectionGuide />

      {/* Create / Edit Modal */}
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <FormDialog<CredentialForm>
          entityName="credential"
          id={editingId}
          title={editingId ? "Edit Credential" : "New Credential"}
          form={form}
          save={handleSaveCredential}
          afterSave={(ok) => ok && void invalidate()}
          setOpen={setDialogOpen}
          size="lg"
          submitText="Save Encrypted"
          cancelText="Cancel"
          fieldLabels={{
            name: "Name",
            authType: "Auth Type",
            headerName: "Header Name",
            apiKey: "API Key",
            token: "Bearer Token",
            username: "Username",
            password: "Password",
            tokenUrl: "Token URL",
            clientId: "Client ID",
            clientSecret: "Client Secret",
            secret: "HMAC Secret",
            privateKey: "SSH Private Key",
            passphrase: "Key Passphrase",
            hostKeyFingerprint: "Host Key Fingerprint",
          }}
        >
          <div className="space-y-3.5 text-xs">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <FormFieldInput
                control={form.control}
                name="name"
                label="Name"
                required
                inputClassName="h-8 text-xs"
              />
              <FormFieldSelect
                control={form.control}
                name="authType"
                label="Auth Type"
                required
                inputClassName="h-8 text-xs"
                options={AUTH_TYPES.map((type) => ({
                  label: type,
                  value: type,
                }))}
              />
            </div>

            <AuthTypeExplainBox
              authType={watchedAuthType}
              headerName={watchedHeaderName}
            />

            {watchedAuthType === "API_KEY" && (
              <div className="space-y-3">
                <FormFieldInput
                  control={form.control}
                  name="headerName"
                  label="Header Name"
                  required
                  inputClassName="h-8 text-xs"
                />
                <FormFieldInput
                  control={form.control}
                  name="apiKey"
                  label="API Key"
                  type="password"
                  required={!watchedHasStoredSecret}
                  placeholder={
                    watchedHasStoredSecret
                      ? "•••••••• (leave blank to keep)"
                      : ""
                  }
                  inputClassName="h-8 text-xs"
                />
              </div>
            )}

            {watchedAuthType === "BEARER_TOKEN" && (
              <div className="space-y-3">
                <FormFieldInput
                  control={form.control}
                  name="token"
                  label="Bearer Token"
                  type="password"
                  required={!watchedHasStoredSecret}
                  placeholder={
                    watchedHasStoredSecret
                      ? "•••••••• (leave blank to keep)"
                      : ""
                  }
                  inputClassName="h-8 text-xs"
                />
              </div>
            )}

            {watchedAuthType === "BASIC_AUTH" && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <FormFieldInput
                  control={form.control}
                  name="username"
                  label="Username"
                  required
                  inputClassName="h-8 text-xs"
                />
                <FormFieldInput
                  control={form.control}
                  name="password"
                  label="Password"
                  type="password"
                  required={!watchedHasStoredSecret}
                  placeholder={
                    watchedHasStoredSecret
                      ? "•••••••• (leave blank to keep)"
                      : ""
                  }
                  inputClassName="h-8 text-xs"
                />
              </div>
            )}

            {watchedAuthType === "OAUTH2_CLIENT_CREDENTIALS" && (
              <div className="space-y-3">
                <FormFieldInput
                  control={form.control}
                  name="tokenUrl"
                  label="Token URL"
                  type="url"
                  required
                  inputClassName="h-8 text-xs"
                />
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <FormFieldInput
                    control={form.control}
                    name="clientId"
                    label="Client ID"
                    required
                    inputClassName="h-8 text-xs"
                  />
                  <FormFieldInput
                    control={form.control}
                    name="clientSecret"
                    label="Client Secret"
                    type="password"
                    required={!watchedHasStoredSecret}
                    placeholder={
                      watchedHasStoredSecret
                        ? "•••••••• (leave blank to keep)"
                        : ""
                    }
                    inputClassName="h-8 text-xs"
                  />
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <FormFieldInput
                    control={form.control}
                    name="scope"
                    label="Scope (optional)"
                    placeholder="read write"
                    inputClassName="h-8 text-xs"
                  />
                  <FormFieldInput
                    control={form.control}
                    name="resource"
                    label="Resource / Audience (optional)"
                    placeholder="https://api.example.com"
                    inputClassName="h-8 text-xs"
                  />
                </div>
              </div>
            )}

            {watchedAuthType === "HMAC_SHA256" && (
              <div className="space-y-3">
                <FormFieldInput
                  control={form.control}
                  name="secret"
                  label="HMAC Secret"
                  type="password"
                  required={!watchedHasStoredSecret}
                  placeholder={
                    watchedHasStoredSecret
                      ? "•••••••• (leave blank to keep)"
                      : ""
                  }
                  inputClassName="h-8 text-xs"
                />
              </div>
            )}

            {watchedAuthType === "SSH_PRIVATE_KEY" && (
              <div className="space-y-3">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <FormFieldInput
                    control={form.control}
                    name="username"
                    label="SSH Username"
                    required
                    placeholder="ubuntu"
                    inputClassName="h-8 text-xs font-mono"
                  />
                  <FormFieldInput
                    control={form.control}
                    name="passphrase"
                    label="Key Passphrase (optional)"
                    type="password"
                    placeholder={
                      watchedHasStoredSecret
                        ? "•••••••• (leave blank to keep)"
                        : ""
                    }
                    inputClassName="h-8 text-xs"
                  />
                </div>
                <FormFieldInput
                  control={form.control}
                  name="privateKey"
                  label="SSH Private Key (PEM / OpenSSH)"
                  type="textarea"
                  required={!watchedHasStoredSecret}
                  placeholder={
                    watchedHasStoredSecret
                      ? "•••••••• (leave blank to keep existing key)"
                      : "-----BEGIN OPENSSH PRIVATE KEY-----"
                  }
                  inputClassName="text-xs font-mono min-h-24"
                />
                <FormFieldInput
                  control={form.control}
                  name="hostKeyFingerprint"
                  label="Host Key Fingerprint (optional, SHA256:...)"
                  placeholder="SHA256:xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
                  inputClassName="h-8 text-xs font-mono"
                />
              </div>
            )}

            {watchedAuthType === "SSH_PASSWORD" && (
              <div className="space-y-3">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <FormFieldInput
                    control={form.control}
                    name="username"
                    label="SSH Username"
                    required
                    placeholder="ubuntu"
                    inputClassName="h-8 text-xs font-mono"
                  />
                  <FormFieldInput
                    control={form.control}
                    name="password"
                    label="SSH Password"
                    type="password"
                    required={!watchedHasStoredSecret}
                    placeholder={
                      watchedHasStoredSecret
                        ? "•••••••• (leave blank to keep)"
                        : ""
                    }
                    inputClassName="h-8 text-xs"
                  />
                </div>
                <FormFieldInput
                  control={form.control}
                  name="hostKeyFingerprint"
                  label="Host Key Fingerprint (optional, SHA256:...)"
                  placeholder="SHA256:xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
                  inputClassName="h-8 text-xs font-mono"
                />
              </div>
            )}

            <FormFieldInput
              control={form.control}
              name="description"
              label="Description"
              inputClassName="h-8 text-xs"
            />
          </div>
        </FormDialog>
      </Dialog>

      {/* Test Connectivity Modal */}
      <Dialog
        open={Boolean(testTarget)}
        onOpenChange={(open) => !open && setTestTarget(null)}
      >
        {(() => {
          const isSsh =
            testTarget?.authType === "SSH_PRIVATE_KEY" ||
            testTarget?.authType === "SSH_PASSWORD";
          const isOAuth2 = testTarget?.authType === "OAUTH2_CLIENT_CREDENTIALS";
          const handleTestConnection = () => {
            if (!isOAuth2 && !testUrl.trim()) {
              setTestUrlError(
                isSsh
                  ? "Target host[:port] is required to test the SSH connection."
                  : "Target URL is required to test the HTTP connection.",
              );
              return;
            }
            setTestUrlError(null);
            testMutation.mutate("connect");
          };
          return (
            <BaseDialog
              title={`Test Credential · ${testTarget?.name ?? ""}`}
              size="sm"
              footer={
                <div className="flex items-center justify-end gap-2 w-full">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={testMutation.isPending}
                    onClick={() => setTestTarget(null)}
                  >
                    Close
                  </Button>
                  {!isOAuth2 && (
                    <LoadingButton
                      type="button"
                      variant="outline"
                      size="sm"
                      loading={
                        testMutation.isPending && activeTestMode === "verify"
                      }
                      disabled={testMutation.isPending}
                      onClick={() => {
                        setTestUrlError(null);
                        testMutation.mutate("verify");
                      }}
                    >
                      Verify Secret
                    </LoadingButton>
                  )}
                  <LoadingButton
                    type="button"
                    size="sm"
                    loading={
                      testMutation.isPending && activeTestMode === "connect"
                    }
                    disabled={testMutation.isPending}
                    onClick={handleTestConnection}
                  >
                    Test Connection
                  </LoadingButton>
                </div>
              }
            >
              <div className="space-y-3 text-xs">
                <div className="space-y-1.5">
                  <Label className="text-xs">
                    {isSsh ? (
                      <>
                        Target Host[:Port]{" "}
                        <span className="text-rose-500">*</span>
                      </>
                    ) : isOAuth2 ? (
                      "Target URL (optional)"
                    ) : (
                      <>
                        Target URL <span className="text-rose-500">*</span>
                      </>
                    )}
                  </Label>
                  <Input
                    type={isSsh ? "text" : "url"}
                    value={testUrl}
                    onChange={(e) => {
                      setTestUrl(e.target.value);
                      if (testUrlError) setTestUrlError(null);
                    }}
                    placeholder={
                      isSsh
                        ? "192.168.1.10:22"
                        : "https://api.example.com/health"
                    }
                    className={`h-8 text-xs font-mono ${
                      testUrlError ? "border-rose-500 focus-visible:ring-rose-500" : ""
                    }`}
                  />
                  {testUrlError ? (
                    <p className="text-[11px] text-rose-500">{testUrlError}</p>
                  ) : (
                    <p className="text-[11px] text-muted-foreground">
                      {isSsh
                        ? "Use Verify Secret to check stored key/password decryption, or enter host[:port] to test a live SSH handshake."
                        : isOAuth2
                          ? "Leave blank to test OAuth2 token exchange only, or enter a URL to test an authenticated request."
                          : "Use Verify Secret to check decryption & header generation, or enter a URL to test a live HTTP request."}
                    </p>
                  )}
                </div>
                {testResult && (
                  <div
                    className={`rounded-xl p-3 text-xs space-y-1 ${
                      !testResult.success
                        ? "bg-rose-500/10 text-rose-500 border border-rose-500/25"
                        : testResult.mode === "verify"
                          ? "bg-blue-500/10 text-blue-500 border border-blue-500/25"
                          : "bg-emerald-500/10 text-emerald-500 border border-emerald-500/25"
                    }`}
                  >
                    <div className="text-[10px] font-bold uppercase tracking-wider">
                      {!testResult.success
                        ? "Failed"
                        : testResult.mode === "verify"
                          ? "Secret Verified (Local Only)"
                          : "Connection Succeeded"}
                    </div>
                    <div>{testResult.message}</div>
                  </div>
                )}
              </div>
            </BaseDialog>
          );
        })()}
      </Dialog>
    </div>
  );
}
