# Luix Scheduler 架构说明

## 1. 定位与设计原则

**Luix Scheduler** 是一个轻量级的定时任务管理平台，把分散在各个应用和服务器上的周期性任务集中起来，统一配置、自动执行并查看运行状态。

1. **通用**：以 HTTP 为主要协议（同步等待或异步回调），另支持通过 SSH 执行命令。业务项目不需要引入 SDK。
2. **部署简单**：后端是单个 Go 程序，前端构建产物由它一并提供。一个容器加一个 PostgreSQL 即可运行。
3. **修改立即生效**：任务、频率、目标与凭证都保存在 PostgreSQL，在控制台修改后无需重启。
4. **安全**：控制台支持 OIDC 单点登录或本地管理员登录；访问下游服务的凭证加密保存。

---

## 2. 技术栈

| 维度 | 选型 | 说明 |
| :--- | :--- | :--- |
| **后端** | Go 1.27、chi | 单个静态二进制（`CGO_ENABLED=0`），每次执行使用独立的 goroutine |
| **基础库** | [`luix-go`](https://github.com/pm6422/luix-go) | OIDC 登录、账号与角色、会话、加密、ID 生成、ntfy、时区、静态文件 |
| **数据库** | PostgreSQL、pgx、sqlc | 手写 SQL，由 sqlc 生成类型安全的 Go 代码 |
| **迁移** | goose | SQL 文件内嵌在程序中，启动时自动执行 |
| **调度** | robfig/cron 解析表达式，自有注册表计时 | 6 位 Cron，精确到秒 |
| **SSH** | `golang.org/x/crypto/ssh` | 支持主机白名单与主机指纹校验 |
| **前端** | React 19、TypeScript、Vite、Tailwind CSS v4、`@luixtech/ui` | TanStack Query 获取数据，页面按需加载 |
| **部署** | `alpine:3.21` 镜像、Docker Compose、GitHub Actions + GHCR | 默认 `GOMEMLIMIT=64MiB` |

---

## 3. 总体架构

```mermaid
flowchart TB
  User(("浏览器")) -->|"OIDC 或本地管理员登录"| Web

  subgraph app["luix-scheduler（单容器 :3005）"]
    Web["React 控制台<br/>静态文件"] --> API["HTTP API<br/>internal/api"]
    API --> Service["业务层<br/>internal/service"]
    Service --> DB[("PostgreSQL")]
    Service -->|"注册 / 取消 / 立即执行"| Registry["调度注册表<br/>每个任务一个计时 goroutine"]
    Registry --> Runner["运行器<br/>防重入、重试、状态更新"]
    Runner --> Auth["凭证解析<br/>AES 解密 / OAuth2 令牌 / HMAC"]
    Runner --> HttpExec["HTTP 执行器"]
    Runner --> SshExec["SSH 执行器"]
    Runner --> Alerter["告警分发（ntfy）"]
    Watchdog["超时扫描"] --> Alerter
    Callback["回调接口<br/>POST /api/callbacks/{runId}"] --> Service
  end

  HttpExec -->|"HTTP"| Target["任意 HTTP 服务"]
  SshExec -->|"SSH"| Host["远程主机或 Docker 宿主机"]
  Target -.->|"长任务完成后回调"| Callback
```

---

## 4. 目录结构

```text
luix-scheduler/
├── cmd/scheduler/          # 启动、组装与停止
├── db/
│   ├── migrations/         # goose 迁移（表结构）
│   └── queries/            # sqlc 查询
├── internal/
│   ├── api/                # 路由与接口
│   ├── service/            # 任务、凭证、告警、执行记录、看板、回调
│   ├── engine/             # 调度注册表、运行器、防重入、超时扫描、日志清理
│   ├── executor/           # HTTP 与 SSH 执行器
│   ├── auth/               # 凭证解析、OAuth2 令牌缓存、HMAC 签名
│   ├── alert/              # 告警筛选与 ntfy 发送
│   ├── config/             # 环境变量
│   ├── model/              # 返回给前端的数据结构
│   └── db/                 # sqlc 生成的代码（不要手改）与迁移执行
├── luix-scheduler-ui/      # React 前端
│   └── src/{components,hooks,lib,views}/
├── migrations.go           # 把迁移文件嵌入程序
├── Dockerfile
├── docker-compose.yml              # 接入已有 PostgreSQL 与 OIDC
├── docker-compose.standalone.yml   # 自带 PostgreSQL，本地管理员登录
└── manage.sh                       # 独立部署的管理脚本
```

---

## 5. 数据库

表结构以 `db/migrations` 为准。业务表的主键由程序生成（TSID 数字字符串，旧数据可能是 UUID）。

### 5.1 `auth_credential`（凭证）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | |
| `name` | `VARCHAR(100)` UNIQUE | 凭证名称 |
| `auth_type` | `VARCHAR(32)` | `NONE` / `API_KEY` / `BEARER_TOKEN` / `BASIC_AUTH` / `HMAC_SHA256` / `OAUTH2_CLIENT_CREDENTIALS` / `SSH_PRIVATE_KEY` / `SSH_PASSWORD` |
| `config_encrypted` | `TEXT` | 用 AES-256-GCM 加密的 JSON |
| `description` | `VARCHAR(255)` | 备注 |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | |

### 5.2 `job_definition`（任务）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | |
| `project_group` | `VARCHAR(64)` | 项目分组 |
| `name` | `VARCHAR(128)` | 任务名称 |
| `enabled` | `BOOLEAN` | 是否启用 |
| `schedule_type` | `VARCHAR(20)` | `CRON` / `FIXED_RATE` / `ONCE` |
| `cron_expr` | `VARCHAR(64)` | 6 位 Cron：秒 分 时 日 月 周，如 `0 0 17 * * MON-FRI`。日与周同时限定时须都满足；日可用 `L` 表示月末，周日可写 `0` 或 `7` |
| `interval_sec` | `INTEGER` | `FIXED_RATE` 的间隔秒数 |
| `timezone` | `VARCHAR(64)` | IANA 时区，默认 `UTC` |
| `executor_type` | `VARCHAR(32)` | `HTTP` / `SSH_SHELL` |
| `target_config` | `JSONB` | HTTP：`url`、`method`、`headers`、`body`、`expectedStatus`、`variableIds`；SSH：`host`、`port`、`workingDir`、`commandMode`、`command`、`env` |
| `credential_id` | `VARCHAR(36)` FK | 关联凭证；HTTP 可空，SSH 必填 |
| `execution_mode` | `VARCHAR(20)` | `SYNC` / `ASYNC_CALLBACK` |
| `timeout_sec` | `INTEGER` | 超时秒数，默认 30 |
| `max_retries` | `INTEGER` | 最大重试次数，默认 0 |
| `retry_backoff_sec` | `INTEGER` | 重试基础间隔，默认 5 |
| `concurrency_policy` | `VARCHAR(20)` | `FORBID`（上次未结束则跳过）/ `ALLOW` |
| `consecutive_failures` | `INTEGER` | 连续失败次数，用于告警阈值 |
| `last_run_at` / `next_run_at` | `TIMESTAMPTZ` | 上次与下次触发时间 |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | |

### 5.3 `job_execution`（执行记录）

每次尝试一条记录，重试会产生新记录。删除任务时一并删除。

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | 即 `runId` |
| `job_id` | `VARCHAR(36)` FK | 所属任务 |
| `trigger_type` | `VARCHAR(20)` | `SCHEDULED` / `MANUAL` / `RETRY` |
| `status` | `VARCHAR(20)` | `RUNNING` / `SUCCEEDED` / `FAILED` / `TIMEOUT` / `SKIPPED` |
| `attempt` | `INTEGER` | 第几次尝试，从 1 开始 |
| `http_status` | `INTEGER` | HTTP 状态码；SSH 任务为命令退出码 |
| `response_snippet` | `TEXT` | HTTP 响应保留前 4096 个字符；SSH 输出默认最多 16 KB |
| `error_message` | `TEXT` | 失败原因 |
| `callback_token_hash` | `VARCHAR(64)` | 等待回调时保存令牌的 SHA-256，结束后清空 |
| `started_at` / `finished_at` | `TIMESTAMPTZ` | |
| `duration_ms` | `BIGINT` | 耗时 |

### 5.4 `alert_channel`（告警通道）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | |
| `name` | `VARCHAR(100)` | 通道名称 |
| `channel_type` | `VARCHAR(32)` | `NTFY` |
| `config_encrypted` | `TEXT` | 加密 JSON：`serverUrl`、`topic`、`token`、`priority`、`notifyEvents`、`projectGroups` |
| `enabled` | `BOOLEAN` | 是否启用 |
| `fail_threshold` | `INTEGER` | 连续失败达到多少次才告警，默认 1 |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | |

### 5.5 `app_variable`（环境变量与密钥）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | |
| `name` | `VARCHAR(100)` UNIQUE | 环境变量名（`^[A-Z_][A-Z0-9_]*$`） |
| `is_secret` | `BOOLEAN` | 为 `true` 时前端掩码、不回传明文，并在日志与告警中自动脱敏为 `***` |
| `value_encrypted` | `TEXT` | 用 AES-256-GCM 加密的值 |
| `description` | `VARCHAR(255)` | 备注 |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | |

### 5.6 账号与会话

- `app_user`、`app_user_role`：登录账号与角色（`ROLE_ADMIN` / `ROLE_VIEWER`），由 `luix-go` 读写。
- `sessions`：登录会话，默认 30 天有效，容器更新后不需要重新登录。

---

## 6. 登录与权限

- **OIDC（`AUTH_MODE=oidc`，默认）**：Authorization Code + PKCE。谁能登录由 `OIDC_ACCESS` 决定：
  - `roles`（默认）：请求 `roles` scope，身份服务里的角色 `luix-scheduler:admin` 对应 `ROLE_ADMIN`，`luix-scheduler:viewer` 对应 `ROLE_VIEWER`，两者都没有则拒绝登录。角色在每次登录时更新，界面上不能修改；停用账号仍在本系统操作。
  - `approval`：首个登录的用户自动成为管理员；之后的新用户为只读角色且默认停用，由管理员启用。
- 程序启动不依赖身份服务，连不上时任务照常运行，只是暂时无法登录，恢复后无需重启。
- **本地（`AUTH_MODE=local`）**：使用 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 登录单个管理员账号。同一地址一分钟内输错 5 次（所有地址合计 30 次）后，该分钟内拒绝登录。
- 每次请求都会核对账号的当前状态，停用账号或在本系统调整角色立即生效。管理员不能停用自己或最后一个管理员。
- 会话 Cookie 的 `Secure` 属性默认跟随请求是否为 HTTPS，可用 `SESSION_COOKIE_SECURE` 固定。

### 接口

| 路径 | 权限 | 说明 |
| :--- | :--- | :--- |
| `/open-api/auth/*`、`/open-api/accounts/user` | 公开 | 登录方式、本地登录、当前用户 |
| `/oauth2/authorization/passport`、`/login/oauth2/code/passport`、`/logout` | 公开 | OIDC 登录、回调与退出 |
| `POST /api/callbacks/{runId}` | 一次性令牌 | 异步任务回调，可加 `?status=FAILED` |
| `/health` | 公开 | 健康检查（旧地址 `/healthz` 仍可用） |
| `/api/dashboard`、`/api/jobs`、`/api/logs`、`/api/alerts` | 登录可读，管理员可改 | 看板、任务、执行记录、告警通道 |
| `/api/accounts/*` | 登录 | 个人时区与时间格式 |
| `/api/credentials`、`/api/users` | 管理员 | 凭证与用户管理 |

---

## 7. 调度与执行

### 7.1 调度注册表

- 启动时读取所有启用的任务，每个任务用一个 goroutine 等待下次触发时间；到点后交给运行器在另一个 goroutine 执行，慢任务不影响调度。
- 新建、修改、启停或删除任务时，立即取消旧的计时并按新配置重新注册。每次触发后更新 `next_run_at`。
- `FIXED_RATE` 从注册或上次触发的时刻起计算间隔，不等待上次执行结束；程序重启后重新计时。
- `ONCE` 触发后自动停用。触发前手动停用会保留目标时间，重新启用后仍按原时间执行；时间已过则须先改时间。启动时若目标时间已过，直接停用，不补执行。
- 停机期间错过的触发不会补执行。

### 7.2 并发控制

`FORBID` 用进程内的锁防止同一任务重叠执行。抢不到锁时记录一条 `SKIPPED`，不算失败，也不告警。异步任务的锁保留到收到回调或超时为止。

### 7.3 重试

每次间隔为 `retry_backoff_sec × 2^(已重试次数)`。

| 情况 | 是否重试 |
| :--- | :--- |
| 网络错误、请求超时、HTTP `5xx` | 重试 |
| 其他不符合预期的 HTTP 状态（如 `4xx`） | 不重试 |
| SSH 连接失败、命令超时 | 重试 |
| SSH 命令退出码非 0、主机指纹不符 | 不重试 |
| 目标或凭证配置错误 | 不重试 |
| 异步任务回调报告失败或等待回调超时 | 不重试 |

超时也会重试，因此下游接口应能承受重复调用，可用 `X-Job-Run-Id` 识别每次尝试。

### 7.4 HTTP 任务

- 默认方法为 `POST`；未设置 `expectedStatus` 时，`2xx` 视为成功。它可以是状态码和范围的列表，如 `200-204,404`。
- 支持在 URL、Header 值与 Request Body 中使用 `{{VAR_NAME}}` 引用 `app_variable`；在计算 `HMAC_SHA256` 签名之前完成替换，且 `is_secret=true` 的值（含 URL 编码形式）在写入执行记录与发送告警前自动脱敏为 `***`。
- `HMAC_SHA256` 对 `时间戳.方法.路径与参数.请求体` 签名，不含域名；`GET` 等不发送请求体的方法按空请求体签名。
- 每次请求附带 `X-Job-Run-Id`、`X-Job-Id`、`X-Job-Attempt`。
- OAuth2 令牌按凭证缓存，到期前更换。

### 7.5 异步回调

1. 请求额外附带 `X-Job-Callback-Url` 与 `X-Job-Callback-Token`。下游应尽快返回，这次请求最多等待 60 秒。
2. 返回预期状态后，执行记录保持 `RUNNING`，等待回调。
3. 下游完成后调用回调地址，令牌放在 `X-Job-Callback-Token` 或 `Authorization: Bearer` 中。请求体可选，格式不限：
   - 报告失败最简单的方式是在回调地址后加 `?status=FAILED`，与请求体的格式无关，且优先于请求体中的状态。
   - JSON 对象或表单可带 `status`（`SUCCEEDED` / `FAILED`）、`message`、`error`、`httpStatus`；只有 `error` 时视为失败。
   - 纯文本作为消息记入日志；全文恰为 `FAILED`、`OK` 等状态词时按该状态处理。
   - 没有给出状态也没有 `error` 时视为成功。以 `{` 开头却不是合法 JSON 的内容返回 `400`，执行保持等待，可以重新回调。
4. 每个令牌只能用一次，已结束的执行再次回调返回 `409`。回调可以早于请求的响应到达，以回调的结果为准。
5. 后台每分钟扫描一次，超过 `timeout_sec` 仍未回调的记录标为 `TIMEOUT`。

回调地址由 `APP_URL` 生成，必须是下游能访问到的地址。

### 7.6 SSH 任务

- 支持单条命令与多行脚本，可指定工作目录。脚本先完整读入再执行，其中命令的标准输入为空，因此读取标准输入的命令（如 `ssh`、`ffmpeg`）不会吞掉脚本余下的部分。
- 支持绑定 `app_variable`（全局密钥/变量）或任务级局部明文变量，通过 SSH `stdin` 注入 `export` 语句，避免密钥出现在远端 `ps` 进程参数中；`is_secret=true` 的值（含 URL 编码形式）在写入执行记录与发送告警前自动脱敏为 `***`。
- 超时上限为 `SHELL_MAX_TIMEOUT_SEC`（默认 600 秒），保存时超出会被拒绝；建立连接（含握手与认证）最多等待 15 秒。
- `SHELL_ALLOWED_HOSTS` 限制可连接的主机；凭证中可固定主机指纹（SHA-256）。

### 7.7 告警

任务的全部重试都失败后才告警。每个通道按事件类型、项目分组和连续失败次数筛选：

- `FAILED` / `TIMEOUT`：连续失败次数达到 `fail_threshold` 后，每次失败都会通知。未选择事件时默认只通知这两种。
- `RECOVERED`：之前的连续失败达到阈值，本次执行成功。

因服务重启而中断的执行不计入连续失败次数，也不告警。

### 7.8 停止与重启

停止时按顺序进行，总时长控制在 Docker 默认的 10 秒以内：

1. 停止定时触发，HTTP 服务最多用 2 秒处理完已有请求。
2. 最多等待 4 秒，让正在执行的任务结束。处于重试等待中的任务不再重试，按失败处理并告警。
3. 仍未结束的同步任务被取消，记录标为 `FAILED`，错误信息以 `Interrupted by scheduler restart` 开头，不再重试。
4. 最多用 2 秒发完告警。

启动时，把遗留的同步 `RUNNING` 记录（没有回调令牌）同样标为 `FAILED`，覆盖进程被强制结束或断电的情况。等待回调的异步记录保持不变，重启后仍可回调或超时。

### 7.9 记录清理

每天 03:30（容器时区）删除超过 `EXECUTION_RETENTION_DAYS`（默认 30 天）的执行记录，运行中的记录除外。也可在执行记录页手动清理。

---

## 8. 控制台页面

| 页面 | 路由 | 内容 |
| :--- | :--- | :--- |
| 首页 | `/` | 未登录为欢迎页；登录后为看板：任务数、24 小时执行次数与成功率、运行中、即将触发、近期失败 |
| 任务 | `/jobs` | 筛选、启停、立即执行、新建与编辑，Cron 触发时间预览 |
| 执行记录 | `/logs` | 按任务与状态筛选、详情、清理 |
| 凭证 | `/settings/credentials` | 管理员可见，支持连通性测试 |
| 告警 | `/settings/alerts` | ntfy 通道配置与测试发送 |
| 个人设置 | `/account` | 时区、时间格式与外观 |
| 用户管理 | `/admin` | 仅 OIDC 模式的管理员可见 |

页面通过定时查询更新状态：看板始终刷新，任务与执行记录只在有任务运行时刷新。

---

## 9. 已知限制

- **只能运行一个实例**：计时与防重入都在进程内，多个实例会重复触发任务。多实例需要先引入数据库锁等分布式协调。
- **重启会中断较长的同步任务**：停止时只等几秒，被中断的任务不会自动补跑；SSH 断开后，远端命令也可能仍在执行。耗时长的任务建议使用异步回调。
- **重启后异步任务不再占用防重入锁**：重启前已发出、仍在等待回调的 `FORBID` 任务，重启后可能与下一次触发重叠。
- **时间统计**：手动触发与定时触发共用 `last_run_at` 与连续失败次数。
