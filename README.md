# Luix Scheduler

Self-hosted scheduler for HTTP and SSH jobs. Runs as one small container with PostgreSQL.

- **Schedules**: cron with seconds, fixed rate or once, with time zones, retries and concurrency control
- **HTTP jobs**: any endpoint, answered directly or later through a callback
- **SSH jobs**: shell commands on a server or the Docker host, with timeout and host key check
- **Credentials**: encrypted with AES-256-GCM; API key, bearer token, basic auth, HMAC, OAuth2, SSH key or password
- **Alerts** through [ntfy](https://ntfy.sh) for failed, timed out and recovered jobs
- **Sign-in** with one administrator account or OIDC (Passport, Logto, Keycloak and others)

![Dashboard](docs/images/dashboard.png)

![Jobs](docs/images/jobs.png)

![Editing a job with its next runs](docs/images/edit-job.png)

## Quick Start

### Standalone, with its own PostgreSQL

`./manage.sh` creates `.env`, and starts, upgrades and backs up the application. Or set `POSTGRES_PASSWORD`, `ADMIN_PASSWORD` and `APP_SECRET_KEY` in `.env` (see [.env.example](.env.example)) and run:

```bash
docker compose -f docker-compose.standalone.yml up -d
```

Open http://localhost:3020 and sign in with `ADMIN_USERNAME` (default `admin`) and `ADMIN_PASSWORD`.

### With an existing PostgreSQL and OIDC

[docker-compose.yml](docker-compose.yml) joins an external Docker network and uses `AUTH_MODE=oidc`:

```bash
docker compose up -d
```

## Who May Sign In

`OIDC_ACCESS` decides who can use the application in OIDC mode:

| Value | Behavior |
| :--- | :--- |
| `roles` *(default)* | The `roles` scope is requested, and the `roles` claim must contain `luix-scheduler:admin` (full access) or `luix-scheduler:viewer` (read-only). Everybody else is rejected. Role changes apply at the next sign-in. |
| `approval` | For providers without a `roles` claim. The first user becomes administrator; later users start disabled and read-only until an administrator enables them. |

Create the roles and assign one to yourself before deploying. In both modes an administrator can disable single users in the application.

## Optional Settings

These environment variables are not passed through by the bundled Compose files; add them under `environment` when needed.

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SHELL_ALLOWED_HOSTS` | *(any host)* | Comma-separated hosts that SSH jobs may connect to |
| `SHELL_MAX_TIMEOUT_SEC` | `600` | Upper limit for SSH job timeouts |
| `SHELL_MAX_OUTPUT_BYTES` | `16384` | Captured SSH output per run |
| `EXECUTION_RETENTION_DAYS` | `30` | Days to keep execution history |
| `SESSION_TIMEOUT_DAYS` | `30` | Session lifetime |
| `COOKIE_SECURE` | *(automatic)* | Forces the cookie's `Secure` flag on or off; by default it follows whether the request used HTTPS |
| `LOG_LEVEL` | `info` | Log level |

The database connection comes from `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, and optionally `POSTGRES_SSLMODE`, or from `DATABASE_URL` (`postgres://…`), which takes precedence.

## Calling Your Services

| Credential | Setup in the target service |
| :--- | :--- |
| `OAUTH2_CLIENT_CREDENTIALS` | Accept JWTs of your identity provider (Spring Boot: `.oauth2ResourceServer(o -> o.jwt(Customizer.withDefaults()))`), and register a machine-to-machine client there |
| `API_KEY` | Check a header, such as `X-Scheduler-Key` |
| `HMAC_SHA256` | Verify `X-Scheduler-Signature` and `X-Scheduler-Timestamp` |
| `SSH_PRIVATE_KEY` | Add a dedicated Ed25519 key to `~/.ssh/authorized_keys`. The Docker host is reachable as `host.docker.internal` |

## Development

Requires Go 1.27, Node.js 22, and a running PostgreSQL with an empty `luix_scheduler` database (the schema is created on startup).

```bash
cp .env.example .env   # Fill in PostgreSQL, encryption key, and OIDC (or AUTH_MODE=local + ADMIN_PASSWORD)
(cd luix-scheduler-ui && npm ci)
npm run dev
```

Unless `APP_ENV=prod`, the backend (`http://localhost:3020`) automatically starts the Vite dev server; open `http://localhost:3025`. Comment out `APP_URL` in `.env` for local development.

| Command | Purpose |
| :--- | :--- |
| `npm run test:backend` | Run `go vet` and the backend tests (the integration tests start PostgreSQL in Docker) |
| `npm run lint:frontend` | Check the UI styles and run the UI tests |
| `npm run sqlc` | Regenerate `internal/db` after changing `db/queries` or `db/migrations` (requires `sqlc`) |
| `npm run build:backend` | Build `bin/luix-scheduler` |
| `npm run build:frontend` | Type-check and build the UI |
| `npm run stop` | Stop the local backend and frontend |

## GitHub Actions Secrets

All are optional; steps are skipped if their secret is missing.

| Secret | Use |
| :--- | :--- |
| `ARCANE_WEBHOOK_URL` | Starts the deployment after the image was built |
| `APP_URL` | Checks that the application is ready again |
| `NTFY_CI_URL` | Address of the ntfy topic for build messages |

## Documentation

See [docs/ARCHITECTURE_DESIGN.md](./docs/ARCHITECTURE_DESIGN.md) (in Chinese) for the architecture, data model, scheduling and retry rules, and known limitations.

## License

Licensed under the [Apache License 2.0](./LICENSE).

Icons: [Remix Icon](https://remixicon.com) ([Remix Icon License 1.0](https://github.com/Remix-Design/RemixIcon/blob/master/License)).
