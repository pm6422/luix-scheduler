# Luix Scheduler

Lightweight universal task scheduling platform for **HTTP** and **SSH Shell** jobs — built with **Go 1.27, PostgreSQL, sqlc, React 19, Vite, Tailwind CSS v4, and `@luixtech/ui`**. Ships as a single static binary in a small Alpine Docker container (`GOMEMLIMIT=64MiB` by default) with standalone admin login or native OIDC SSO and encrypted credentials.

## Features

- **Flexible Scheduling**: 6-field cron with seconds (`sec min hour day month weekday`), fixed-rate, and one-time triggers with IANA timezones, concurrency control (`FORBID` / `ALLOW`), exponential backoff retries, and one-click manual execution.
- **Multi-Protocol Executors**:
  - **HTTP (`SYNC` / `ASYNC_CALLBACK`)**: Call any HTTP endpoint with custom headers/payloads, supporting synchronous responses as well as `202 Accepted` async callbacks with timeout watchdogs.
  - **SSH Shell (`SSH_SHELL`)**: Run shell commands on remote Linux servers or the Docker host over SSH with optional working directory, per-job timeout enforcement, 16 KB bounded stdout/stderr capture, optional host allowlist (`SHELL_ALLOWED_HOSTS`), and SHA-256 host key fingerprint pinning.
- **Encrypted Credentials**: AES-256-GCM storage supporting `NONE`, `API_KEY`, `BEARER_TOKEN`, `BASIC_AUTH`, `HMAC_SHA256`, `OAUTH2_CLIENT_CREDENTIALS` (auto-cached/refreshed JWT), `SSH_PRIVATE_KEY`, and `SSH_PASSWORD`, with built-in connectivity testing.
- **Dual Authentication Modes**:
  - **Standalone (`AUTH_MODE=local`)**: Zero external identity provider required — sign in with a single configured administrator account (`ADMIN_USERNAME` / `ADMIN_PASSWORD`) with sessions persisted in PostgreSQL. Default in `docker-compose.standalone.yml`.
  - **OIDC SSO (`AUTH_MODE=oidc`, app default)**: Native OIDC SSO (Passport, Logto, Keycloak, etc.). Access follows the roles of the identity provider, or approval by an administrator in the application (see [Who May Sign In](#who-may-sign-in)). Jobs keep running while the identity provider is unreachable; only sign-in is affected.
- **Observability & Alerts**: Paginated execution history with automatic retention cleanup and Ntfy alerts (`FAILED` / `TIMEOUT` / `RECOVERED`) with group and failure-threshold filtering.
- **Modern UI**: Responsive Light / Dark / System themes and mobile-first navigation powered by `@luixtech/ui`.

## Tech Stack

| Layer | Stack |
| :--- | :--- |
| **Backend** | Go 1.27, [`luix-go`](https://github.com/pm6422/luix-go) (OIDC, accounts, sessions, ntfy), chi, PostgreSQL (pgx + sqlc), goose migrations, robfig/cron, `x/crypto/ssh` |
| **Frontend** | React 19, TypeScript, Vite, Tailwind CSS v4, `@luixtech/ui` (shadcn/ui + Solar Icons) |
| **Deployment** | Single Alpine Docker container (`alpine:3.21`), GitHub Actions + GHCR |

## Quick Start

### Local Development

Requires Go 1.27, Node.js 22, and a running PostgreSQL with an empty `luix_scheduler` database (the schema is created on startup).

```bash
cp .env.example .env   # Fill in PostgreSQL, encryption key, and OIDC (or AUTH_MODE=local + ADMIN_PASSWORD)
(cd luix-scheduler-ui && npm ci)
npm run dev
```

Unless `APP_ENV=prod`, the backend (`http://localhost:3005`) automatically starts the Vite dev server; open `http://localhost:3006`. Comment out `APP_URL` in `.env` for local development.

| Command | Purpose |
| :--- | :--- |
| `npm run test:backend` | Run `go vet` and the backend tests (the integration tests start PostgreSQL in Docker) |
| `npm run lint:frontend` | Check the UI styles and run the UI tests |
| `npm run sqlc` | Regenerate `internal/db` after changing `db/queries` or `db/migrations` (requires `sqlc`) |
| `npm run build:backend` | Build `bin/luix-scheduler` |
| `npm run build:frontend` | Type-check and build the UI |
| `npm run stop` | Stop the local backend and frontend |

### Docker Compose

#### Standalone (Bundled PostgreSQL + Local Admin Login)

Run the interactive helper (guides `.env` creation, starting/upgrading without touching PostgreSQL, tailing logs, and DB backups):

```bash
./manage.sh
```

Or run Docker Compose directly with [docker-compose.standalone.yml](./docker-compose.standalone.yml) (set `POSTGRES_PASSWORD`, `ADMIN_PASSWORD`, and `APP_SECRET_KEY` in `.env`):

```bash
docker compose -f docker-compose.standalone.yml up -d
```

The app listens on port `3005` by default — sign in with `ADMIN_USERNAME` (default `admin`) and `ADMIN_PASSWORD`.

#### Shared Infrastructure (External PostgreSQL + OIDC SSO)

If you already run PostgreSQL on an external Docker network with an OIDC identity provider (`AUTH_MODE=oidc`), use [docker-compose.yml](./docker-compose.yml):

```bash
docker compose up -d
```

#### Who May Sign In

`OIDC_ACCESS` decides who can use the application in OIDC mode:

| Value | Behavior |
| :--- | :--- |
| `roles` *(default)* | The `roles` scope is requested, and the `roles` claim must contain `luix-scheduler:admin` (full access) or `luix-scheduler:viewer` (read-only). Everybody else is rejected. Role changes apply at the next sign-in. |
| `approval` | For providers without a `roles` claim. The first user becomes administrator; later users start disabled and read-only until an administrator enables them. |

Create the roles and assign one to yourself before deploying. In both modes an administrator can disable single users in the application.

### Optional Settings

These environment variables are not passed through by the bundled Compose files; add them under `environment` when needed.

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SHELL_ALLOWED_HOSTS` | *(any host)* | Comma-separated hosts that SSH jobs may connect to |
| `SHELL_MAX_TIMEOUT_SEC` | `600` | Upper limit for SSH job timeouts |
| `SHELL_MAX_OUTPUT_BYTES` | `16384` | Captured SSH output per run |
| `EXECUTION_RETENTION_DAYS` | `30` | Days to keep execution history |
| `SESSION_TIMEOUT_DAYS` | `30` | Session lifetime |
| `SESSION_COOKIE_SECURE` | *(automatic)* | Forces the cookie's `Secure` flag on or off; by default it follows whether the request used HTTPS |
| `LOG_LEVEL` | `info` | Log level |

The database connection comes from `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, and optionally `POSTGRES_SSLMODE`, or from `DATABASE_URL` (`postgres://…`), which takes precedence.

## Service Integration

- **OAuth2 / OIDC (Recommended for Spring Boot)**: Register a machine-to-machine client (`client_credentials`) in your identity provider, enable `.oauth2ResourceServer(o -> o.jwt(Customizer.withDefaults()))` in the target service, and configure an `OAUTH2_CLIENT_CREDENTIALS` credential in Luix Scheduler.
- **API Key / HMAC (Any Language)**: Validate a custom header (e.g., `X-Scheduler-Key`) with `API_KEY`, or verify `X-Scheduler-Timestamp` + `X-Scheduler-Signature` (`HMAC_SHA256`) on Java, Python, Go, or Node endpoints.
- **SSH Shell on Docker Host**: `docker-compose.yml` maps `host.docker.internal:host-gateway` out of the box. Create an `SSH_PRIVATE_KEY` credential using a dedicated Ed25519 key (optionally restricted with `from="172.16.0.0/12"` in `~/.ssh/authorized_keys`), then target `host.docker.internal` in your `SSH_SHELL` job.

## CI/CD (GitHub Actions Secrets)

`.github/workflows/docker-publish.yml` builds and pushes the image to GHCR on pushes to `main` or releases. Configure the following optional repository secrets under **Settings → Secrets and variables → Actions** (unset steps are skipped automatically):

| Secret | Example | Purpose |
| :--- | :--- | :--- |
| `ARCANE_WEBHOOK_URL` | `https://arcane.example.com/api/webhooks/trigger/wh_...` | Arcane Inbound Webhook URL to trigger rolling updates |
| `NTFY_CI_URL` | `https://ntfy.sh/your-random-ci-topic` | Ntfy topic URL for build/deploy success and failure notifications |
| `APP_URL` | `https://scheduler.example.com` | Optional public app URL for post-deploy readiness check and ntfy icon |

## Documentation

See [docs/ARCHITECTURE_DESIGN.md](./docs/ARCHITECTURE_DESIGN.md) (in Chinese) for the architecture, data model, scheduling and retry rules, and known limitations.

## License

Licensed under the [Apache License 2.0](./LICENSE).

Icons: [Solar Icons](https://www.figma.com/community/file/1166831539721848736) by 480 Design, licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
