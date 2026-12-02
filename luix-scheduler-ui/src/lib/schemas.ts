import { z } from "zod";

function isValidHttpUrl(value: string): boolean {
  try {
    const parsed = new URL(value.trim());
    return parsed.protocol === "http:" || parsed.protocol === "https:";
  } catch {
    return false;
  }
}

export const jobFormSchema = z
  .object({
    id: z.string().optional(),
    name: z.string().trim().min(1, "Job name is required"),
    projectGroup: z.string().trim().min(1, "Project group is required"),
    enabled: z.boolean(),
    scheduleType: z.enum(["CRON", "FIXED_RATE", "ONCE"]),
    cronExpr: z.string().optional(),
    intervalSec: z.coerce.number().int().min(1, "Must be at least 1 second").optional(),
    onceRunAt: z.string().optional(),
    timezone: z.string().trim().min(1, "Timezone is required"),
    executorType: z.enum(["HTTP", "SSH_SHELL"]),
    httpUrl: z.string().optional(),
    httpMethod: z.string().min(1),
    httpHeadersText: z.string().optional(),
    httpBody: z.string().optional(),
    httpExpectedStatus: z.string().optional(),
    sshHost: z.string().optional(),
    sshPort: z.coerce.number().int().min(1, "Min 1").max(65535, "Max 65535").optional(),
    sshWorkingDir: z.string().optional(),
    sshCommand: z.string().optional(),
    credentialId: z.string().optional(),
    executionMode: z.enum(["SYNC", "ASYNC_CALLBACK"]),
    timeoutSec: z.coerce
      .number()
      .int()
      .min(1, "Min 1s")
      .max(3600, "Max 3600s"),
    maxRetries: z.coerce
      .number()
      .int()
      .min(0, "Min 0")
      .max(10, "Max 10"),
    retryBackoffSec: z.coerce
      .number()
      .int()
      .min(1, "Min 1s")
      .max(600, "Max 600s"),
    concurrencyPolicy: z.enum(["FORBID", "ALLOW"]),
  })
  .superRefine((data, ctx) => {
    if (data.scheduleType === "CRON") {
      const expr = (data.cronExpr || "").trim();
      if (!expr) {
        ctx.addIssue({
          code: "custom",
          path: ["cronExpr"],
          message: "Cron expression is required",
        });
      } else if (expr.split(/\s+/).length !== 6) {
        ctx.addIssue({
          code: "custom",
          path: ["cronExpr"],
          message: "Spring Cron must have 6 fields (sec min hour day month weekday)",
        });
      }
    }
    if (data.scheduleType === "FIXED_RATE") {
      if (!data.intervalSec || data.intervalSec < 1) {
        ctx.addIssue({
          code: "custom",
          path: ["intervalSec"],
          message: "Interval must be at least 1 second",
        });
      }
    }
    if (data.scheduleType === "ONCE") {
      if (!(data.onceRunAt || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["onceRunAt"],
          message: "One-time trigger date & time is required",
        });
      }
    }
    if (data.executorType === "HTTP") {
      const url = (data.httpUrl || "").trim();
      if (!url) {
        ctx.addIssue({
          code: "custom",
          path: ["httpUrl"],
          message: "Target URL is required",
        });
      } else if (!isValidHttpUrl(url)) {
        ctx.addIssue({
          code: "custom",
          path: ["httpUrl"],
          message: "Must be a valid http:// or https:// URL",
        });
      }
      const headers = (data.httpHeadersText || "").trim();
      if (headers.startsWith("{")) {
        try {
          const parsed = JSON.parse(headers);
          if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
            ctx.addIssue({
              code: "custom",
              path: ["httpHeadersText"],
              message: "Headers JSON must be a key-value object",
            });
          }
        } catch {
          ctx.addIssue({
            code: "custom",
            path: ["httpHeadersText"],
            message: "Invalid JSON syntax in headers",
          });
        }
      }
    } else if (data.executorType === "SSH_SHELL") {
      if (!(data.sshHost || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["sshHost"],
          message: "SSH host is required",
        });
      }
      if (!(data.sshCommand || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["sshCommand"],
          message: "SSH command is required",
        });
      }
      if (!(data.credentialId || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["credentialId"],
          message: "SSH credential is required",
        });
      }
    }
  });

export const credentialFormSchema = z
  .object({
    id: z.string().optional(),
    name: z.string().trim().min(1, "Credential name is required"),
    authType: z.enum([
      "NONE",
      "API_KEY",
      "BEARER_TOKEN",
      "BASIC_AUTH",
      "OAUTH2_CLIENT_CREDENTIALS",
      "HMAC_SHA256",
      "SSH_PRIVATE_KEY",
      "SSH_PASSWORD",
    ]),
    description: z.string().optional(),
    headerName: z.string().optional(),
    apiKey: z.string().optional(),
    token: z.string().optional(),
    username: z.string().optional(),
    password: z.string().optional(),
    secret: z.string().optional(),
    tokenUrl: z.string().optional(),
    clientId: z.string().optional(),
    clientSecret: z.string().optional(),
    scope: z.string().optional(),
    resource: z.string().optional(),
    privateKey: z.string().optional(),
    passphrase: z.string().optional(),
    hostKeyFingerprint: z.string().optional(),
    hasStoredSecret: z.boolean().optional(),
  })
  .superRefine((data, ctx) => {
    const hasSecret = Boolean(data.hasStoredSecret);
    if (data.authType === "API_KEY") {
      if (!(data.headerName || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["headerName"],
          message: "Header name is required",
        });
      }
      if (!hasSecret && !(data.apiKey || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["apiKey"],
          message: "API key is required",
        });
      }
    } else if (data.authType === "BEARER_TOKEN") {
      if (!hasSecret && !(data.token || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["token"],
          message: "Bearer token is required",
        });
      }
    } else if (data.authType === "BASIC_AUTH") {
      if (!(data.username || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["username"],
          message: "Username is required",
        });
      }
      if (!hasSecret && !(data.password || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["password"],
          message: "Password is required",
        });
      }
    } else if (data.authType === "OAUTH2_CLIENT_CREDENTIALS") {
      const tokenUrl = (data.tokenUrl || "").trim();
      if (!tokenUrl) {
        ctx.addIssue({
          code: "custom",
          path: ["tokenUrl"],
          message: "Token URL is required",
        });
      } else if (!isValidHttpUrl(tokenUrl)) {
        ctx.addIssue({
          code: "custom",
          path: ["tokenUrl"],
          message: "Must be a valid http:// or https:// URL",
        });
      }
      if (!(data.clientId || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["clientId"],
          message: "Client ID is required",
        });
      }
      if (!hasSecret && !(data.clientSecret || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["clientSecret"],
          message: "Client secret is required",
        });
      }
    } else if (data.authType === "HMAC_SHA256") {
      if (!hasSecret && !(data.secret || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["secret"],
          message: "HMAC secret is required",
        });
      }
    } else if (data.authType === "SSH_PRIVATE_KEY") {
      if (!(data.username || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["username"],
          message: "SSH username is required",
        });
      }
      if (!hasSecret && !(data.privateKey || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["privateKey"],
          message: "SSH private key is required",
        });
      }
    } else if (data.authType === "SSH_PASSWORD") {
      if (!(data.username || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["username"],
          message: "SSH username is required",
        });
      }
      if (!hasSecret && !(data.password || "").trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["password"],
          message: "SSH password is required",
        });
      }
    }
  });

export const alertFormSchema = z
  .object({
    id: z.string().optional(),
    name: z.string().trim().min(1, "Channel name is required"),
    enabled: z.boolean(),
    failThreshold: z.coerce
      .number()
      .int()
      .min(1, "Min 1")
      .max(100, "Max 100"),
    serverUrl: z
      .string()
      .trim()
      .min(1, "Server URL is required")
      .refine(isValidHttpUrl, "Must be a valid http:// or https:// URL"),
    topic: z.string().trim().min(1, "Topic is required"),
    token: z.string().optional(),
    clearToken: z.boolean().optional(),
    priority: z.coerce.number().int().min(1).max(5),
    notifyFailed: z.boolean(),
    notifyTimeout: z.boolean(),
    notifyRecovered: z.boolean(),
    projectGroupsText: z.string().optional(),
    hasStoredToken: z.boolean().optional(),
  })
  .superRefine((data, ctx) => {
    if (!data.notifyFailed && !data.notifyTimeout && !data.notifyRecovered) {
      ctx.addIssue({
        code: "custom",
        path: ["notifyFailed"],
        message: "Select at least one notification event",
      });
    }
  });
