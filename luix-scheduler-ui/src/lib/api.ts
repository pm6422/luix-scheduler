import axios from "axios";
import type { DisplayPreferencesPayload, DisplayTimeFormat } from "@luixtech/ui";

export const http = axios.create({
  baseURL: "/api",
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
  getConfig: () => http.get<AuthConfig>("/auth/config").then((r) => r.data),
  login: (body: { username: string; password: string }) =>
    http.post("/auth/login", body),
};

export const accountApi = {
  /** Null when nobody is signed in, or somebody who may not use this application. */
  getCurrentUser: () =>
    http
      .get<CurrentUser>("/users/me", {
        validateStatus: (status) => [200, 401, 403].includes(status),
      })
      .then((r) => (r.status === 200 ? r.data : null)),
  updatePreferences: (body: DisplayPreferencesPayload) =>
    http.patch("/users/me", body),
  getTimeZones: () =>
    http
      .get<Array<{ dictCode: string; dictName: string }>>("/time-zones")
      .then((r) => r.data),
};

export const dashboardApi = {
  getStats: () => http.get<DashboardStats>("/dashboard").then((r) => r.data),
};

export const jobsApi = {
  list: (params?: { group?: string; q?: string }) =>
    http.get<JobView[]>("/jobs", { params }).then((r) => r.data),
  groups: () => http.get<string[]>("/jobs/groups").then((r) => r.data),
  getForm: (id: string) =>
    http.get<JobForm>(`/jobs/${id}`).then((r) => r.data),
  create: (form: JobForm) => http.post("/jobs", form),
  update: (id: string, form: JobForm) => http.put(`/jobs/${id}`, form),
  toggle: (id: string) =>
    http.post<JobView>(`/jobs/${id}/toggle`).then((r) => r.data),
  run: (id: string) =>
    http
      .post<{ runId: string; jobName: string }>(`/jobs/${id}/run`)
      .then((r) => r.data),
  delete: (id: string) => http.delete(`/jobs/${id}`),
  previewCron: (cronExpr: string, timezone: string) =>
    http
      .post<{ nextRuns: string[]; error: string | null }>(
        "/jobs/cron-preview",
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
    http
      .get<{ page: PageResult<LogView>; hasRunning: boolean }>("/logs", {
        params,
      })
      .then((r) => r.data),
  detail: (id: string) =>
    http.get<LogView>(`/logs/${id}`).then((r) => r.data),
  delete: (id: string) => http.delete(`/logs/${id}`),
  previewCleanup: (params?: {
    jobId?: string;
    status?: string;
    olderThanHours?: number;
  }) =>
    http
      .get<{ matchedCount: number; retentionDays: number }>(
        "/logs/cleanup/preview",
        { params },
      )
      .then((r) => r.data),
  cleanup: (body?: {
    jobId?: string;
    status?: string;
    olderThanHours?: number;
  }) =>
    http
      .post<{ deletedCount: number }>("/logs/cleanup", body ?? {})
      .then((r) => r.data),
};

export const credentialsApi = {
  list: () => http.get<CredentialView[]>("/credentials").then((r) => r.data),
  getForm: (id: string) =>
    http.get<CredentialForm>(`/credentials/${id}`).then((r) => r.data),
  create: (form: CredentialForm) => http.post("/credentials", form),
  update: (id: string, form: CredentialForm) =>
    http.put(`/credentials/${id}`, form),
  delete: (id: string) => http.delete(`/credentials/${id}`),
  test: (id: string, testUrl?: string) =>
    http
      .post<{ success: boolean; message: string }>(
        `/credentials/${id}/test`,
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
  list: () => http.get<VariableView[]>("/variables").then((r) => r.data),
  getForm: (id: string) =>
    http.get<VariableForm>(`/variables/${id}`).then((r) => r.data),
  create: (form: VariableForm) =>
    http.post<VariableView>("/variables", form).then((r) => r.data),
  update: (id: string, form: VariableForm) =>
    http.put<VariableView>(`/variables/${id}`, form).then((r) => r.data),
  delete: (id: string) => http.delete(`/variables/${id}`),
};

export const alertsApi = {
  list: () => http.get<AlertChannelView[]>("/alerts").then((r) => r.data),
  getForm: (id: string) =>
    http.get<AlertChannelForm>(`/alerts/${id}`).then((r) => r.data),
  create: (form: AlertChannelForm) => http.post("/alerts", form),
  update: (id: string, form: AlertChannelForm) =>
    http.put(`/alerts/${id}`, form),
  toggle: (id: string) =>
    http.post<AlertChannelView>(`/alerts/${id}/toggle`).then((r) => r.data),
  test: (id: string) =>
    http
      .post<{ success: boolean; message: string }>(`/alerts/${id}/test`)
      .then((r) => r.data),
  delete: (id: string) => http.delete(`/alerts/${id}`),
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
    http.get<UserSummary[]>("/users", { params }).then((r) => r.data),
  availableRoles: () =>
    http
      .get<AvailableRolesResponse>("/users/available-roles")
      .then((r) => r.data),
  update: (
    id: string,
    body: { role?: string; roleIds?: string[]; enabled?: boolean },
  ) => http.put<UserSummary>(`/users/${id}`, body).then((r) => r.data),
  delete: (id: string) => http.delete(`/users/${id}`),
  batchUpdateStatus: (ids: string[], enabled: boolean) =>
    http
      .put<{ affectedCount: number }>("/users/batch/status", {
        ids,
        enabled,
      })
      .then((r) => r.data),
  batchDelete: (ids: string[]) =>
    http
      .post<{ affectedCount: number }>("/users/batch/delete", { ids })
      .then((r) => r.data),
};
