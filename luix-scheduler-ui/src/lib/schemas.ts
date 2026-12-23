import { z } from "zod";

const optionalString = () =>
  z.preprocess((v) => (v === null ? undefined : v), z.string().optional());

const optionalBoolean = () =>
  z.preprocess((v) => (v === null ? undefined : v), z.boolean().optional());

/**
 * Merges server-returned edit form values onto clean defaults while ignoring `null` / `undefined`
 * fields so controlled inputs and Zod string/number validators never receive `null`.
 */
export function mergeFormDefaults<T extends object>(
  defaults: T,
  incoming: Partial<T>,
): T {
  const merged = { ...defaults };
  for (const [key, value] of Object.entries(incoming)) {
    if (value !== null && value !== undefined) {
      (merged as Record<string, unknown>)[key] = value;
    }
  }
  return merged;
}

function sanitizeTemplateUrl(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) return trimmed;
  return trimmed
    .replace(/^\{\{[A-Z_][A-Z0-9_]*\}\}/, "https://placeholder")
    .replace(/\{\{[A-Z_][A-Z0-9_]*\}\}/g, "placeholder");
}

function isValidHttpUrl(value: string): boolean {
  try {
    const parsed = new URL(value.trim());
    return parsed.protocol === "http:" || parsed.protocol === "https:";
  } catch {
    return false;
  }
}

function isValidHttpJobUrl(value: string): boolean {
  return isValidHttpUrl(sanitizeTemplateUrl(value));
}

/**
 * Accepts a list such as "200-204, 404". Keep it in sync with ParseExpectedStatus in
 * internal/executor/http.go.
 */
export function isValidExpectedStatus(spec: string): boolean {
  return spec.split(",").every((raw) => {
    const part = raw.trim();
    if (!part) return true;
    const match = /^(\d{3})(?:\s*-\s*(\d{3}))?$/.exec(part);
    if (!match) return false;
    const from = Number(match[1]);
    const to = Number(match[2] ?? match[1]);
    return from >= 100 && to <= 599 && from <= to;
  });
}

/** Splits a list of project groups; their names may contain spaces. */
export function splitProjectGroups(text: string): string[] {
  return text
    .split(/[,，\r\n]+/)
    .map((group) => group.trim())
    .filter(Boolean);
}

/** Tells whether jobs of the given executor type can use a credential. */
export function credentialFitsExecutor(
  authType: string,
  executorType: string,
): boolean {
  const isSsh = authType === "SSH_PRIVATE_KEY" || authType === "SSH_PASSWORD";
  return isSsh === (executorType === "SSH_SHELL");
}

const envNameRegex = /^[A-Za-z_][A-Za-z0-9_]*$/;
const vaultVarNameRegex = /^[A-Z_][A-Z0-9_]*$/;

export const sshEnvBindingSchema = z.object({
  name: z.string().trim(),
  source: z.enum(["VARIABLE", "INLINE"]),
  variableId: optionalString(),
  value: optionalString(),
});

export const jobFormSchema = z
  .object({
    id: optionalString(),
    name: z.string().trim().min(1, "Job name is required"),
    projectGroup: z.string().trim().min(1, "Project group is required"),
    enabled: z.boolean(),
    scheduleType: z.enum(["CRON", "FIXED_RATE", "ONCE"]),
    cronExpr: optionalString(),
    intervalSec: z.preprocess(
      (v) => (v === null || v === "" ? undefined : v),
      z.coerce.number().int().min(1, "Must be at least 1 second").optional(),
    ),
    onceRunAt: optionalString(),
    timezone: z.string().trim().min(1, "Timezone is required"),
    executorType: z.enum(["HTTP", "SSH_SHELL"]),
    httpUrl: optionalString(),
    httpMethod: z.preprocess(
      (v) => (v === null || v === "" ? "POST" : v),
      z.string().min(1),
    ),
    httpHeadersText: optionalString(),
    httpBody: optionalString(),
    httpExpectedStatus: optionalString(),
    sshHost: optionalString(),
    sshPort: z.preprocess(
      (v) => (v === null || v === "" ? undefined : v),
      z.coerce.number().int().min(1, "Min 1").max(65535, "Max 65535").optional(),
    ),
    sshWorkingDir: optionalString(),
    sshCommandMode: z.preprocess(
      (v) => (v === null || v === "" || v === undefined ? "COMMAND" : v),
      z.enum(["COMMAND", "SCRIPT"]),
    ),
    sshCommand: optionalString(),
    sshEnv: z.array(sshEnvBindingSchema).optional(),
    credentialId: optionalString(),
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
          message: "Cron must have 6 fields (sec min hour day month weekday)",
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
      } else if (!isValidHttpJobUrl(url)) {
        ctx.addIssue({
          code: "custom",
          path: ["httpUrl"],
          message: "Must be a valid http:// or https:// URL",
        });
      }
      if (!isValidExpectedStatus(data.httpExpectedStatus || "")) {
        ctx.addIssue({
          code: "custom",
          path: ["httpExpectedStatus"],
          message: "Use codes or ranges such as 200-204,404",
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
      const seenEnv = new Set<string>();
      (data.sshEnv || []).forEach((binding, index) => {
        const envName = binding.name.trim();
        if (!envName) {
          ctx.addIssue({
            code: "custom",
            path: ["sshEnv"],
            message: `Environment variable row #${index + 1}: name is required`,
          });
        } else if (!envNameRegex.test(envName)) {
          ctx.addIssue({
            code: "custom",
            path: ["sshEnv"],
            message: `Invalid environment variable name "${envName}"`,
          });
        } else if (seenEnv.has(envName)) {
          ctx.addIssue({
            code: "custom",
            path: ["sshEnv"],
            message: `Duplicate environment variable "${envName}"`,
          });
        } else {
          seenEnv.add(envName);
        }
        if (binding.source === "VARIABLE" && !(binding.variableId || "").trim()) {
          ctx.addIssue({
            code: "custom",
            path: ["sshEnv"],
            message: `Select a variable for "${envName || `#${index + 1}`}"`,
          });
        }
      });
    }
  });

export const credentialFormSchema = z
  .object({
    id: optionalString(),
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
    description: optionalString(),
    headerName: optionalString(),
    apiKey: optionalString(),
    token: optionalString(),
    username: optionalString(),
    password: optionalString(),
    secret: optionalString(),
    tokenUrl: optionalString(),
    clientId: optionalString(),
    clientSecret: optionalString(),
    scope: optionalString(),
    resource: optionalString(),
    privateKey: optionalString(),
    passphrase: optionalString(),
    hostKeyFingerprint: optionalString(),
    hasStoredSecret: optionalBoolean(),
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

export const variableFormSchema = z
  .object({
    id: optionalString(),
    name: z
      .string()
      .trim()
      .transform((v) => v.toUpperCase())
      .refine((v) => v.length > 0, "Variable name is required")
      .refine((v) => v.length <= 100, "Variable name must be at most 100 characters")
      .refine(
        (v) => vaultVarNameRegex.test(v),
        "Must start with A-Z or _ and contain only A-Z, 0-9, and _",
      ),
    isSecret: z.boolean(),
    value: optionalString(),
    description: optionalString(),
    hasStoredValue: optionalBoolean(),
  })
  .superRefine((data, ctx) => {
    const hasStored = Boolean(data.hasStoredValue);
    const val = data.value ?? "";
    if (!hasStored && val.length === 0) {
      ctx.addIssue({
        code: "custom",
        path: ["value"],
        message: "Value is required",
      });
    }
  });

export const alertFormSchema = z
  .object({
    id: optionalString(),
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
    token: optionalString(),
    clearToken: optionalBoolean(),
    priority: z.coerce.number().int().min(1).max(5),
    notifyFailed: z.boolean(),
    notifyTimeout: z.boolean(),
    notifyRecovered: z.boolean(),
    projectGroupsText: optionalString(),
    hasStoredToken: optionalBoolean(),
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
