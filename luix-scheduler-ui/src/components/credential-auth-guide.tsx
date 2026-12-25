import {
  InfoCircleIcon as InfoCircleBoldDuotone,
} from "@solar-icons/react/bold-duotone";

interface AuthTypeExplainBoxProps {
  authType: string;
  headerName?: string;
}

const codeClass =
  "bg-muted px-1.5 py-0.5 rounded font-mono text-[11px] text-foreground";

/** Inside dialogs: same font and size as the text around it, without a chip. */
const inlineCodeClass = "font-sans font-semibold text-foreground";

export function AuthTypeExplainBox({
  authType,
  headerName,
}: AuthTypeExplainBoxProps) {
  const effectiveHeader = headerName?.trim() || "X-API-Key";

  return (
    <div className="rounded-xl border border-border/60 p-3 text-xs space-y-1.5 leading-relaxed">
      {authType === "NONE" && (
        <>
          <div className="font-semibold text-foreground">
            NONE (No Authentication)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it sends:
            </strong>{" "}
            Sends the request directly without any authentication headers.
          </p>
          <p className="text-foreground/80">
            <strong className="font-semibold text-foreground">
              Downstream check:
            </strong>{" "}
            Endpoint accepts requests directly without identity verification
            (recommended only on private networks or with IP allowlists).
          </p>
          <p className="text-muted-foreground">
            <strong className="font-semibold text-foreground/80">
              Best for:
            </strong>{" "}
            Private health checks, internal webhooks, or open test endpoints.
          </p>
        </>
      )}

      {authType === "API_KEY" && (
        <>
          <div className="font-semibold text-foreground">
            API_KEY (Custom Header Key · Recommended for Internal Services)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it sends:
            </strong>{" "}
            Automatically attaches the header{" "}
            <code className={inlineCodeClass}>{effectiveHeader}: &lt;API Key&gt;</code>.
          </p>
          <p className="text-foreground/80">
            <strong className="font-semibold text-foreground">
              Downstream check:
            </strong>{" "}
            Read this header and verify it matches the configured secret; reject
            mismatches with <code className={inlineCodeClass}>401</code>.
          </p>
          <p className="text-muted-foreground">
            <strong className="font-semibold text-foreground/80">
              Best for:
            </strong>{" "}
            Self-hosted internal APIs — minimal integration effort, never
            expires, and easy to rotate in one place.
          </p>
        </>
      )}

      {authType === "BEARER_TOKEN" && (
        <>
          <div className="font-semibold text-foreground">
            BEARER_TOKEN (Long-lived Static Bearer Token)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it sends:
            </strong>{" "}
            Automatically adds the standard header:{" "}
            <code className={inlineCodeClass}>Authorization: Bearer &lt;Token&gt;</code>.
          </p>
          <p className="text-foreground/80">
            <strong className="font-semibold text-foreground">
              Downstream check:
            </strong>{" "}
            Extract the token after <code className={inlineCodeClass}>Bearer</code> in
            the <code className={inlineCodeClass}>Authorization</code> header and
            verify its validity and permissions; return{" "}
            <code className={inlineCodeClass}>401</code> if invalid.
          </p>
          <p className="text-muted-foreground">
            <strong className="font-semibold text-foreground/80">
              Best for:
            </strong>{" "}
            <strong className="font-semibold text-foreground/90">
              Long-lived static tokens
            </strong>{" "}
            issued by third-party platforms (GitHub PAT, Cloudflare, Stripe,
            OpenAI, Grafana, Ntfy API tokens).
          </p>
          <p className="text-amber-500 text-xs">
            <strong className="font-semibold">Warning:</strong> Do not use for
            expiring short-lived JWTs (e.g. 1-hour login tokens). Use{" "}
            <code className="font-sans font-semibold">
              OAUTH2_CLIENT_CREDENTIALS
            </code>{" "}
            for dynamic JWTs.
          </p>
        </>
      )}

      {authType === "BASIC_AUTH" && (
        <>
          <div className="font-semibold text-foreground">
            BASIC_AUTH (HTTP Basic Username &amp; Password)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it sends:
            </strong>{" "}
            Base64-encodes <code className={inlineCodeClass}>username:password</code>{" "}
            into{" "}
            <code className={inlineCodeClass}>
              Authorization: Basic &lt;base64&gt;
            </code>
            .
          </p>
          <p className="text-foreground/80">
            <strong className="font-semibold text-foreground">
              Downstream check:
            </strong>{" "}
            Downstream service or gateway (e.g. Nginx) decodes the credentials
            and validates them; returns <code className={inlineCodeClass}>401</code>{" "}
            on mismatch.
          </p>
          <p className="text-muted-foreground">
            <strong className="font-semibold text-foreground/80">
              Best for:
            </strong>{" "}
            Nginx Basic Auth, Jenkins, Elasticsearch, and legacy ops/monitoring
            endpoints. Use over HTTPS or trusted private networks.
          </p>
        </>
      )}

      {authType === "OAUTH2_CLIENT_CREDENTIALS" && (
        <>
          <div className="font-semibold text-foreground">
            OAUTH2_CLIENT_CREDENTIALS (Automated Service-to-Service JWT)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it sends:
            </strong>{" "}
            Exchanges{" "}
            <code className={inlineCodeClass}>Client ID + Client Secret</code> at the
            identity provider for a short-lived JWT, caches and refreshes it
            before expiry, and sends{" "}
            <code className={inlineCodeClass}>Authorization: Bearer &lt;JWT&gt;</code>.
          </p>
          <div className="text-foreground/80 space-y-1">
            <p>
              <strong className="font-semibold text-foreground">
                Downstream check:
              </strong>{" "}
              Verify the JWT signature and expiry using the identity provider
              public keys, and optionally check:
            </p>
            <ul className="list-disc list-inside pl-1 space-y-0.5 text-foreground/90">
              <li>
                <strong className="font-semibold">
                  API Resource (JWT <code className={inlineCodeClass}>aud</code>)
                </strong>
                : Ensures the token was issued for{" "}
                <strong className="font-semibold">this service</strong> (must
                match the Resource Indicator of the API resource in Passport).
              </li>
              <li>
                <strong className="font-semibold">
                  Scope (JWT <code className={inlineCodeClass}>scope</code>)
                </strong>
                : Ensures the token grants the required permissions
                (space-separated); leaving it blank requests all permissions
                assigned to the app role on that resource.
              </li>
            </ul>
          </div>
          <p className="text-muted-foreground">
            <strong className="font-semibold text-foreground/80">
              Best for:
            </strong>{" "}
            Automated backend-to-backend calls without user login (create a
            Machine-to-machine app in Passport and assign roles).
          </p>
        </>
      )}

      {authType === "HMAC_SHA256" && (
        <>
          <div className="font-semibold text-foreground">
            HMAC_SHA256 (Tamper-Proof &amp; Anti-Replay Request Signing)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it sends:
            </strong>{" "}
            Never transmits the raw secret. Computes a signature per request and
            sends <code className={inlineCodeClass}>X-Scheduler-Timestamp</code> (Unix
            seconds) and{" "}
            <code className={inlineCodeClass}>
              X-Scheduler-Signature: sha256=&lt;hex&gt;
            </code>{" "}
            over{" "}
            <code className={inlineCodeClass}>
              timestamp.METHOD.pathWithQuery.body
            </code>
            .
          </p>
          <p className="text-foreground/80">
            <strong className="font-semibold text-foreground">
              Downstream check:
            </strong>{" "}
            Verify the timestamp is within an allowed window (e.g. ±5 min
            against replay), recompute HMAC-SHA256 with the shared secret, and
            compare signatures.
          </p>
          <p className="text-muted-foreground">
            <strong className="font-semibold text-foreground/80">
              Best for:
            </strong>{" "}
            Public webhooks or security-sensitive endpoints requiring payload
            integrity and replay protection.
          </p>
        </>
      )}

      {authType === "SSH_PRIVATE_KEY" && (
        <>
          <div className="font-semibold text-foreground">
            SSH_PRIVATE_KEY (Recommended for Remote Shell Jobs)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it connects:
            </strong>{" "}
            Authenticates over SSH using an encrypted OpenSSH / Ed25519 / RSA
            private key held strictly in memory (never written to disk).
          </p>
          <p className="text-foreground/80">
            <strong className="font-semibold text-foreground">
              Security best practice:
            </strong>{" "}
            Use a dedicated low-privilege Linux user, pin the{" "}
            <code className={inlineCodeClass}>SHA256:...</code> Host Key Fingerprint
            (shown on Test), or restrict{" "}
            <code className={inlineCodeClass}>authorized_keys</code> with{" "}
            <code className={inlineCodeClass}>command=&quot;...&quot;</code>.
          </p>
          <p className="text-muted-foreground">
            <strong className="font-semibold text-foreground/80">
              Best for:
            </strong>{" "}
            Scheduled remote shell tasks (DB backups, disk cleanup, server
            maintenance) with zero agent installation on target hosts.
          </p>
        </>
      )}

      {authType === "SSH_PASSWORD" && (
        <>
          <div className="font-semibold text-foreground">
            SSH_PASSWORD (SSH Username &amp; Password)
          </div>
          <p className="text-foreground/85">
            <strong className="font-semibold text-foreground">
              How it connects:
            </strong>{" "}
            Authenticates over SSH using a username and AES-256-GCM encrypted
            password.
          </p>
          <p className="text-amber-500 text-xs">
            <strong className="font-semibold">Tip:</strong> Prefer{" "}
            <code className="font-sans font-semibold">
              SSH_PRIVATE_KEY
            </code>{" "}
            whenever possible, and pin the server{" "}
            <code className="font-sans font-semibold">
              SHA256:...
            </code>{" "}
            Host Key Fingerprint to prevent MITM attacks.
          </p>
        </>
      )}
    </div>
  );
}

const GUIDE_ITEMS = [
  {
    type: "API_KEY",
    description: (
      <>
        Sends a fixed key in a custom header (e.g.{" "}
        <code className={codeClass}>X-Scheduler-Key</code>). Best for internal
        services with zero expiration risk.
      </>
    ),
  },
  {
    type: "BEARER_TOKEN",
    description: (
      <>
        Sends{" "}
        <code className={codeClass}>Authorization: Bearer &lt;token&gt;</code>.
        Use only for{" "}
        <strong className="font-semibold text-foreground/90">
          long-lived static tokens
        </strong>{" "}
        (GitHub PAT, Cloudflare, etc.), never short-lived JWTs.
      </>
    ),
  },
  {
    type: "BASIC_AUTH",
    description: (
      <>
        Sends Base64-encoded{" "}
        <code className={codeClass}>username:password</code>. Suitable for Nginx
        Basic Auth, Jenkins, or legacy ops endpoints.
      </>
    ),
  },
  {
    type: "OAUTH2_CLIENT_CREDENTIALS",
    description: (
      <>
        Exchanges{" "}
        <code className={codeClass}>client_id + client_secret</code> at the
        identity provider and automatically refreshes short-lived JWTs. Ideal
        for OAuth2 APIs.
      </>
    ),
  },
  {
    type: "HMAC_SHA256",
    description: (
      <>
        Signs each request timestamp and payload in headers without transmitting
        the raw secret. Prevents tampering and replay on public webhooks.
      </>
    ),
  },
  {
    type: "SSH_PRIVATE_KEY",
    description: (
      <>
        Authenticates remote <code className={codeClass}>SSH Shell</code> jobs
        via Ed25519/RSA private key with optional Host Key Fingerprint pinning.
        Zero extra daemon needed on target servers.
      </>
    ),
  },
];

export function AuthTypeSelectionGuide() {
  return (
    <div className="rounded-2xl border border-border/60 bg-card/60 p-4 space-y-3">
      <div className="flex items-center gap-2 text-xs font-semibold text-foreground">
        <InfoCircleBoldDuotone size={16} className="text-muted-foreground shrink-0" />
        <span>Authentication Type Selection Guide</span>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2.5 text-xs">
        {GUIDE_ITEMS.map((item) => (
          <div
            key={item.type}
            className="rounded-xl border border-border/50 bg-background/70 p-3 space-y-1.5"
          >
            <div className="font-mono text-[11px] font-bold text-foreground">
              {item.type}
            </div>
            <p className="text-muted-foreground leading-relaxed">
              {item.description}
            </p>
          </div>
        ))}
      </div>
    </div>
  );
}
