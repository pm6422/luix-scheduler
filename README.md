# Luix Scheduler

Lightweight universal task scheduling platform for **HTTP** and **SSH Shell** jobs — built with **Java 25, Spring Boot 4.1, PostgreSQL, jOOQ, Liquibase, React 19, Vite, Tailwind CSS v4, and `@luixtech/ui`**. Ships as a single lightweight Alpine Docker container (~128 MB JVM cap) with standalone admin login or native OIDC SSO and encrypted credentials.

## Features

- **Flexible Scheduling**: 6-field Spring Cron, fixed-rate, and one-time triggers with IANA timezones, concurrency control (`FORBID` / `ALLOW`), exponential backoff retries, and one-click manual execution.
- **Multi-Protocol Executors**:
  - **HTTP (`SYNC` / `ASYNC_CALLBACK`)**: Call any HTTP endpoint with custom headers/payloads, supporting synchronous responses as well as `202 Accepted` async callbacks with timeout watchdogs.
  - **SSH Shell (`SSH_SHELL`)**: Run shell commands on remote Linux servers or the Docker host over SSH (JSch) with optional working directory, per-job timeout enforcement, 16 KB bounded stdout/stderr capture, optional host allowlist (`application.shell.allowed-hosts`), and SHA-256 host key fingerprint pinning.
- **Encrypted Credentials**: AES-256-GCM storage supporting `NONE`, `API_KEY`, `BEARER_TOKEN`, `BASIC_AUTH`, `HMAC_SHA256`, `OAUTH2_CLIENT_CREDENTIALS` (auto-cached/refreshed JWT), `SSH_PRIVATE_KEY`, and `SSH_PASSWORD`, with built-in connectivity testing.
- **Dual Authentication Modes**:
  - **Standalone (`AUTH_MODE=local`)**: Zero external identity provider required — sign in with a single configured administrator account (`ADMIN_USERNAME` / `ADMIN_PASSWORD`) backed by persistent JDBC sessions. Default in `docker-compose.yml`.
  - **OIDC SSO (`AUTH_MODE=oidc`, app default)**: Native OIDC SSO (Passport, Logto, Keycloak, etc.) with automatic first-user admin bootstrap, new users disabled by default pending admin approval, and self/last-admin lockout protection.
- **Observability & Alerts**: Paginated execution history with automatic retention cleanup and Ntfy alerts (`FAILED` / `TIMEOUT` / `RECOVERED`) with group and failure-threshold filtering.
- **Modern UI**: Responsive Light / Dark / System themes and mobile-first navigation powered by `@luixtech/ui`.

## Tech Stack

| Layer | Stack |
| :--- | :--- |
| **Backend** | Java 25, Spring Boot 4.1, Spring Security (OIDC), PostgreSQL, jOOQ, Liquibase, JSch |
| **Frontend** | React 19, TypeScript, Vite, Tailwind CSS v4, `@luixtech/ui` (shadcn/ui + Solar Icons) |
| **Deployment** | Single Alpine Docker container (`eclipse-temurin:25-jre-alpine`), GitHub Actions + GHCR |

## Quick Start

### Local Development

```bash
cp .env.example .env   # Fill in PostgreSQL, OIDC, and encryption key
./mvnw spring-boot:run
```

In `dev` profile, the backend (`http://localhost:3005`) automatically starts the Vite frontend dev server (`http://localhost:3006`).

### Docker Compose

1. Create a `.env` file from `.env.example` and set `POSTGRES_PASSWORD`, `ADMIN_PASSWORD`, and `SCHEDULER_ENCRYPTION_KEY`.
2. Start Luix Scheduler (in standalone `AUTH_MODE=local` mode) together with a bundled PostgreSQL 18 container:

```bash
./manage.sh
```

Or run Docker Compose directly:

```bash
docker compose up -d
```

The interactive `./manage.sh` helper guides first-time `.env` creation, starting/upgrading the app without touching PostgreSQL, tailing logs, and creating database backups. The app listens on port `3005` by default — sign in with `ADMIN_USERNAME` (default `admin`) and `ADMIN_PASSWORD`.

> Running with an existing PostgreSQL instance, external Docker network, and OIDC SSO (`AUTH_MODE=oidc`)? Use [docker-compose.external-db.yml](./docker-compose.external-db.yml) instead (`docker compose -f docker-compose.external-db.yml up -d`).

## Service Integration

- **OAuth2 / OIDC (Recommended for Spring Boot)**: Register a machine-to-machine client (`client_credentials`) in your identity provider, enable `.oauth2ResourceServer(o -> o.jwt(Customizer.withDefaults()))` in the target service, and configure an `OAUTH2_CLIENT_CREDENTIALS` credential in Luix Scheduler.
- **API Key / HMAC (Any Language)**: Validate a custom header (e.g., `X-Scheduler-Key`) with `API_KEY`, or verify `X-Scheduler-Timestamp` + `X-Scheduler-Signature` (`HMAC_SHA256`) on Java, Python, Go, or Node endpoints.
- **SSH Shell on Docker Host**: `docker-compose.yml` maps `host.docker.internal:host-gateway` out of the box. Create an `SSH_PRIVATE_KEY` credential using a dedicated Ed25519 key (optionally restricted with `from="172.16.0.0/12"` in `~/.ssh/authorized_keys`), then target `host.docker.internal` in your `SSH_SHELL` job.

## CI/CD (GitHub Actions Secrets)

`.github/workflows/docker-publish.yml` builds and pushes the image to GHCR on pushes to `main` or releases. Configure the following optional repository secrets under **Settings → Secrets and variables → Actions** (unset steps are skipped automatically):

| Secret | Example | Purpose |
| :--- | :--- | :--- |
| `WATCHTOWER_URL` | `https://watchtower.example.com/v1/update` | Watchtower HTTP API endpoint to trigger rolling updates |
| `WATCHTOWER_TOKEN` | `your-watchtower-api-token` | Bearer token for the Watchtower webhook (required with `WATCHTOWER_URL`) |
| `NTFY_URL` | `https://ntfy.sh/your-random-ci-topic` | Ntfy topic URL for build/deploy success and failure notifications |
| `APP_URL` | `https://scheduler.example.com` | Optional public app URL for post-deploy readiness check and ntfy icon |

## Documentation

See [docs/ARCHITECTURE_DESIGN.md](./docs/ARCHITECTURE_DESIGN.md) for architecture details.

## License

Licensed under the [Apache License 2.0](./LICENSE).
