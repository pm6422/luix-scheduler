import axios from "axios";
import type { DisplayPreferencesPayload, DisplayTimeFormat } from "@luixtech/ui";

export const api = axios.create({
  baseURL: "",
  withCredentials: true,
});

export interface AuthConfig {
  mode: "oidc" | "local";
  /** Null in local mode. */
  oidcLoginUrl: string | null;
  /** Where the logo of the identity provider is. */
  oidcOrigin: string | null;
  /** The identity provider assigns the roles, so they cannot be edited here. */
  rolesManaged: boolean;
}

export interface CurrentUser {
  id: string;
  name: string;
  email: string;
  picture: string | null;
  /** Null when times follow the browser. */
  timeZoneId: string | null;
  timeFormatId: DisplayTimeFormat;
  enabled: boolean;
  roleIds: string[];
  isAdmin: boolean;
}

export interface JobDefinition {
  id: string;
  name: string;
  projectGroup: string;
  description?: string | null;
  enabled: boolean;
  scheduleType: "CRON" | "FIXED_RATE" | "ONCE";
  cronExpr?: string | null;
  intervalSec?: number | null;
  runAt?: string | null;
  timezone: string;
  executorType: "HTTP" | "SSH_SHELL";
  executionMode?: "SYNC" | "ASYNC_CALLBACK" | null;
  nextRunAt?: string | null;
  consecutiveFailures: number;
  updatedAt?: string | null;
}

export interface JobView {
  job: JobDefinition;
  targetSummary: string;
  scheduleSummary: string;
  credentialName?: string | null;
  running: boolean;
}

export interface SSHEnvBinding {
  name: string;
  source: "VARIABLE" | "INLINE";
  variableId?: string;
  value?: string;
}

export interface JobForm {
  id?: string;
  name: string;
  projectGroup: string;
  enabled: boolean;
  scheduleType: "CRON" | "FIXED_RATE" | "ONCE";
  cronExpr?: string;
  intervalSec?: number;
  onceRunAt?: string;
  timezone: string;
  executorType: "HTTP" | "SSH_SHELL";
  httpUrl?: string;
  httpMethod: string;
  httpHeadersText?: string;
  httpBody?: string;
  httpExpectedStatus?: string;
  sshHost?: string;
  sshPort?: number;
  sshWorkingDir?: string;
  sshCommandMode?: "COMMAND" | "SCRIPT";
  sshCommand?: string;
  sshEnv?: SSHEnvBinding[];
  credentialId?: string;
  executionMode: "SYNC" | "ASYNC_CALLBACK";
  timeoutSec: number;
  maxRetries: number;
  retryBackoffSec: number;
  concurrencyPolicy: "FORBID" | "ALLOW";
}

export interface JobExecution {
  id: string;
  jobId: string;
  triggerType: string;
  status: "RUNNING" | "SUCCEEDED" | "FAILED" | "TIMEOUT" | "SKIPPED";
  attempt: number;
  httpStatus?: number | null;
  durationMs?: number | null;
  startedAt?: string | null;
  finishedAt?: string | null;
  errorMessage?: string | null;
  responseSnippet?: string | null;
}

export interface LogView {
  execution: JobExecution;
  jobName: string;
  projectGroup: string;
  executorType?: "HTTP" | "SSH_SHELL" | null;
}

export interface PageResult<T> {
  content: T[];
  number: number;
  size: number;
  totalElements: number;
  totalPages: number;
  hasPrevious: boolean;
  hasNext: boolean;
}

export interface DashboardStats {
  totalJobs: number;
  enabledJobs: number;
  runningCount: number;
  executions24h: number;
  succeeded24h: number;
  failed24h: number;
  successRate24h: string;
  runningJobs: LogView[];
  upcomingJobs: JobDefinition[];
  recentFailures: LogView[];
}

export interface CredentialView {
  id: string;
  name: string;
  authType:
    | "NONE"
    | "API_KEY"
    | "BEARER_TOKEN"
    | "BASIC_AUTH"
    | "OAUTH2_CLIENT_CREDENTIALS"
    | "HMAC_SHA256"
    | "SSH_PRIVATE_KEY"
    | "SSH_PASSWORD";
  maskedSummary: string;
  description?: string | null;
  usageCount: number;
  updatedAt?: string | null;
}

export interface CredentialForm {
  id?: string;
  name: string;
  authType: CredentialView["authType"];
  description?: string;
  headerName?: string;
  apiKey?: string;
  token?: string;
  username?: string;
  password?: string;
  secret?: string;
  tokenUrl?: string;
  clientId?: string;
  clientSecret?: string;
  scope?: string;
  resource?: string;
  privateKey?: string;
  passphrase?: string;
  hostKeyFingerprint?: string;
  hasStoredSecret?: boolean;
}

export interface AlertChannelView {
  id: string;
  name: string;
  serverUrl: string;
  topic: string;
  maskedToken?: string | null;
  priority: number;
  enabled: boolean;
  failThreshold: number;
  notifyEvents: string[];
  projectGroups: string[];
  updatedAt?: string | null;
}

export interface AlertChannelForm {
  id?: string;
  name: string;
  enabled: boolean;
  failThreshold: number;
  serverUrl: string;
  topic: string;
  token?: string;
  clearToken?: boolean;
  hasStoredToken?: boolean;
  priority: number;
  notifyFailed: boolean;
  notifyTimeout: boolean;
  notifyRecovered: boolean;
  projectGroupsText?: string;
}

export interface UserSummary {
  id: string;
  username: string;
  email: string;
  name: string;
  picture?: string | null;
  roleIds: string[];
  enabled: boolean;
  lastSignInAt?: string | null;
  createdAt?: string | null;
  updatedAt?: string | null;
}

export const authApi = {
  getConfig: () => api.get<AuthConfig>("/api/auth/config").then((r) => r.data),
  login: (body: { username: string; password: string }) =>
    api.post("/api/auth/login", body),
};

export const accountApi = {
  /** Null when nobody is signed in, or somebody who may not use this application. */
  getCurrentUser: () =>
    api
      .get<CurrentUser>("/api/users/me", {
        validateStatus: (status) => [200, 401, 403].includes(status),
      })
      .then((r) => (r.status === 200 ? r.data : null)),
  updatePreferences: (body: DisplayPreferencesPayload) =>
    api.patch("/api/users/me", body),
  getTimeZones: () =>
    api
      .get<Array<{ dictCode: string; dictName: string }>>("/api/time-zones")
      .then((r) => r.data),
};

export const dashboardApi = {
  getStats: () => api.get<DashboardStats>("/api/dashboard").then((r) => r.data),
};

export const jobsApi = {
  list: (params?: { group?: string; q?: string }) =>
    api.get<JobView[]>("/api/jobs", { params }).then((r) => r.data),
  groups: () => api.get<string[]>("/api/jobs/groups").then((r) => r.data),
  getForm: (id: string) =>
    api.get<JobForm>(`/api/jobs/${id}`).then((r) => r.data),
  create: (form: JobForm) => api.post("/api/jobs", form),
  update: (id: string, form: JobForm) => api.put(`/api/jobs/${id}`, form),
  toggle: (id: string) =>
    api.post<JobView>(`/api/jobs/${id}/toggle`).then((r) => r.data),
  run: (id: string) =>
    api
      .post<{ runId: string; jobName: string }>(`/api/jobs/${id}/run`)
      .then((r) => r.data),
  delete: (id: string) => api.delete(`/api/jobs/${id}`),
  previewCron: (cronExpr: string, timezone: string) =>
    api
      .post<{ nextRuns: string[]; error: string | null }>(
        "/api/jobs/cron-preview",
        { cronExpr, timezone },
      )
      .then((r) => r.data),
};

export const logsApi = {
  list: (params?: {
    jobId?: string;
    status?: string;
    page?: number;
    size?: number;
  }) =>
    api
      .get<{ page: PageResult<LogView>; hasRunning: boolean }>("/api/logs", {
        params,
      })
      .then((r) => r.data),
  detail: (id: string) =>
    api.get<LogView>(`/api/logs/${id}`).then((r) => r.data),
  delete: (id: string) => api.delete(`/api/logs/${id}`),
  previewCleanup: (params?: {
    jobId?: string;
    status?: string;
    olderThanHours?: number;
  }) =>
    api
      .get<{ matchedCount: number; retentionDays: number }>(
        "/api/logs/cleanup/preview",
        { params },
      )
      .then((r) => r.data),
  cleanup: (body?: {
    jobId?: string;
    status?: string;
    olderThanHours?: number;
  }) =>
    api
      .post<{ deletedCount: number }>("/api/logs/cleanup", body ?? {})
      .then((r) => r.data),
};

export const credentialsApi = {
  list: () => api.get<CredentialView[]>("/api/credentials").then((r) => r.data),
  getForm: (id: string) =>
    api.get<CredentialForm>(`/api/credentials/${id}`).then((r) => r.data),
  create: (form: CredentialForm) => api.post("/api/credentials", form),
  update: (id: string, form: CredentialForm) =>
    api.put(`/api/credentials/${id}`, form),
  delete: (id: string) => api.delete(`/api/credentials/${id}`),
  test: (id: string, testUrl?: string) =>
    api
      .post<{ success: boolean; message: string }>(
        `/api/credentials/${id}/test`,
        { testUrl },
      )
      .then((r) => r.data),
};

export interface VariableView {
  id: string;
  name: string;
  isSecret: boolean;
  value: string;
  maskedValue: string;
  description?: string | null;
  usageCount: number;
  updatedAt?: string | null;
}

export interface VariableForm {
  id?: string;
  name: string;
  isSecret: boolean;
  value?: string;
  description?: string;
  hasStoredValue?: boolean;
}

export const variablesApi = {
  list: () => api.get<VariableView[]>("/api/variables").then((r) => r.data),
  getForm: (id: string) =>
    api.get<VariableForm>(`/api/variables/${id}`).then((r) => r.data),
  create: (form: VariableForm) =>
    api.post<VariableView>("/api/variables", form).then((r) => r.data),
  update: (id: string, form: VariableForm) =>
    api.put<VariableView>(`/api/variables/${id}`, form).then((r) => r.data),
  delete: (id: string) => api.delete(`/api/variables/${id}`),
};

export const alertsApi = {
  list: () => api.get<AlertChannelView[]>("/api/alerts").then((r) => r.data),
  getForm: (id: string) =>
    api.get<AlertChannelForm>(`/api/alerts/${id}`).then((r) => r.data),
  create: (form: AlertChannelForm) => api.post("/api/alerts", form),
  update: (id: string, form: AlertChannelForm) =>
    api.put(`/api/alerts/${id}`, form),
  toggle: (id: string) =>
    api.post<AlertChannelView>(`/api/alerts/${id}/toggle`).then((r) => r.data),
  test: (id: string) =>
    api
      .post<{ success: boolean; message: string }>(`/api/alerts/${id}/test`)
      .then((r) => r.data),
  delete: (id: string) => api.delete(`/api/alerts/${id}`),
};

export interface RoleOption {
  id: string;
  name: string;
  label: string;
}

export interface AvailableRolesResponse {
  roles: RoleOption[];
  singleRole: boolean;
}

export const usersApi = {
  list: (params?: { search?: string; role?: string; enabled?: boolean }) =>
    api.get<UserSummary[]>("/api/users", { params }).then((r) => r.data),
  availableRoles: () =>
    api
      .get<AvailableRolesResponse>("/api/users/available-roles")
      .then((r) => r.data),
  update: (
    id: string,
    body: { role?: string; roleIds?: string[]; enabled?: boolean },
  ) => api.put<UserSummary>(`/api/users/${id}`, body).then((r) => r.data),
  delete: (id: string) => api.delete(`/api/users/${id}`),
  batchUpdateStatus: (ids: string[], enabled: boolean) =>
    api
      .put<{ affectedCount: number }>("/api/users/batch/status", {
        ids,
        enabled,
      })
      .then((r) => r.data),
  batchDelete: (ids: string[]) =>
    api
      .post<{ affectedCount: number }>("/api/users/batch/delete", { ids })
      .then((r) => r.data),
};
