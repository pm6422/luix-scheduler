# Luix Scheduler 总体架构与设计大纲

## 1. 项目定位与设计原则

**Luix Scheduler** 是一套面向多项目的**轻量级通用定时任务调度中心**，用于将分散在各个 Java、Python、Node、Go 服务中的定时任务统一收口管理。

### 核心设计原则
1. **通用跨项目**：以 **HTTP** 为通用主协议（同步等待 & `202` 异步回调），无需在业务项目中引入厚重的私有 SDK，仅依赖 PostgreSQL 即可运行。
2. **极简单体交付**：后端 Java Spring Boot + 前端 Thymeleaf + HTMX + Alpine.js + Tailwind CSS / Basecoat UI，**零 `node_modules`、零 Nginx、单 JAR 单容器交付**。
3. **动态热更新**：所有任务、频率（Cron / 固定间隔）、目标接口、鉴权凭证均持久化在 PostgreSQL 中，在控制台修改后立即生效，无需重启服务。
4. **原生 SSO 与安全闭环**：控制台登录接入标准 OIDC 身份认证中心；下游目标接口的服务间鉴权由内置「凭证中心」加密托管，并支持 OAuth2 Client Credentials 自动刷新 Token。

---

## 2. 技术栈选型

| 维度 | 选型 | 说明 |
| :--- | :--- | :--- |
| **运行时 & 框架** | Java 25 + Spring Boot 4.1.0 | 开启虚拟线程（`spring.threads.virtual.enabled=true`），高并发 I/O 调度开销极低 |
| **数据库 & 迁移** | PostgreSQL + jOOQ + Liquibase | 独立库 `luix_scheduler`，零 Hibernate/JPA 反射代理开销；编译期自动由 Testcontainers PostgreSQL + Liquibase 生成类型安全 jOOQ Schema |
| **会话持久化** | Spring Session JDBC | 复用 PostgreSQL 持久化登录态（30 天有效），容器滚动发版不掉登录 |
| **控制台认证** | Spring Security + OAuth2 Client (OIDC) | 支持标准 OIDC 身份提供商登录（如 Logto / Keycloak / Auth0 等） |
| **Web 前端** | Thymeleaf + HTMX + Alpine.js + Tailwind CSS / Basecoat UI | 无刷新局部更新、实时轮询执行日志、轻量弹窗与表单联动、中英双语 |
| **容器部署** | Eclipse Temurin 25 JRE + Docker Compose | 单容器交付，支持健康检查与自动滚动更新 |

---

## 3. 系统总体架构

```mermaid
flowchart TB
  User(("管理员浏览器")) -->|"OIDC SSO 登录"| Web["Web 控制台<br/>Thymeleaf + HTMX + Alpine.js"]

  subgraph app["luix-scheduler (单容器 :3005)"]
    Web --> Service["业务服务层<br/>Job / Credential / Execution / Alert"]
    Service --> DB[("PostgreSQL<br/>luix_scheduler")]
    Service -->|"动态注册/取消/热更新"| Engine["动态调度引擎<br/>ThreadPoolTaskScheduler + CronTrigger"]
    Engine --> Runner["任务运行器 (虚拟线程)<br/>防重入锁 + 超时 + 重试退避"]
    Runner --> Auth["凭证解析器<br/>AES 解密 / OAuth2 Token 缓存 / HMAC 签名"]
    Runner --> HttpExec["HTTP Executor<br/>同步等待 / 202 异步回调"]
    CallbackAPI["异步回调 API<br/>POST /api/callbacks/{runId}"] --> Service
    Runner --> Alerter["告警分发器<br/>Ntfy"]
  end

  HttpExec -->|"HTTP + Bearer/API-Key/HMAC"| JavaApp["Java / Spring Boot 业务服务"]
  HttpExec -->|"HTTP"| OtherApp["任意 Python / Go / 外部 Webhook"]
  JavaApp -.->|"长任务完成回调"| CallbackAPI
```

---

## 4. 工程目录结构

```text
luix-scheduler/
├── docs/
│   └── ARCHITECTURE_DESIGN.md          # 本总体设计大纲
├── src/
│   ├── main/
│   │   ├── java/com/luixtech/scheduler/
│   │   │   ├── LuixSchedulerApplication.java
│   │   │   ├── config/                 # Security(OIDC)、I18n、SchedulerProperties、线程池配置
│   │   │   ├── domain/                 # 领域模型 POJO & enums（JobDefinition, JobExecution, AuthCredential, AlertChannel, AppUser, PageResult）
│   │   │   ├── repository/             # jOOQ DSLContext Repository（类型安全 SQL，基于 target/generated-sources/jooq）
│   │   │   ├── engine/                 # 动态调度注册表（Cron/Interval 加载、热更新、取消、防重入锁、重试运行器）
│   │   │   ├── executor/               # 执行器插件接口 JobExecutor 及实现（HttpJobExecutor）
│   │   │   ├── auth/                   # 凭证加解密（AES-GCM）、OAuth2 Client Credentials Token 缓存与自动刷新、HMAC 签名器
│   │   │   ├── alert/                  # 告警通道实现（NtfyAlerter, AlertDispatcher）
│   │   │   ├── service/                # 任务管理、执行记录查询、凭证管理、统计看板服务
│   │   │   └── web/                    # Thymeleaf 页面与 HTMX 片段控制器
│   │   │       └── api/                # 异步任务回调接口（/api/callbacks/{runId}）与健康探针
│   │   └── resources/
│   │       ├── config/
│   │       │   ├── application.yml
│   │       │   ├── application-dev.yml
│   │       │   ├── application-prod.yml
│   │       │   └── liquibase/          # master.xml & changelog/
│   │       ├── i18n/                   # messages.properties (en) & messages_zh.properties (zh)
│   │       ├── templates/
│   │       │   ├── layout/base.html    # 全局侧边栏/顶栏/移动端 Dock 布局
│   │       │   ├── landing/            # 未登录欢迎页
│   │       │   ├── dashboard/          # 概览看板（运行态、成功率、近期失败）
│   │       │   ├── jobs/               # 任务列表、新建/编辑表单、Cron 预览片段
│   │       │   ├── executions/         # 执行日志分页、详情弹窗、实时轮询片段
│   │       │   ├── credentials/        # 凭证管理与测试连通性
│   │       │   └── alerts/             # 告警通道配置
│   │       └── static/
│   │           ├── css/app.css
│   │           └── images/logo.png
│   └── test/java/com/luixtech/scheduler/
├── pom.xml
├── mvnw & .mvn/
├── Dockerfile
├── docker-compose.yml
├── .env.example
└── README.md
```

---

## 5. 数据库表结构规划（4 张业务表 + 2 张会话表）

### 5.1 `auth_credential`（鉴权凭证表）
统一托管各项目的访问密钥，敏感字段使用 **AES-256-GCM** 加密存储。

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | UUID |
| `name` | `VARCHAR(100)` UNIQUE | 凭证名称（如 `oauth2-service-client`、`service-api-key`） |
| `auth_type` | `VARCHAR(32)` | `NONE` / `API_KEY` / `BEARER_TOKEN` / `BASIC_AUTH` / `HMAC_SHA256` / `OAUTH2_CLIENT_CREDENTIALS` |
| `config_encrypted` | `TEXT` | 加密后的 JSON（按类型存 `headerName`/`apiKey`/`tokenUrl`/`clientId`/`clientSecret`/`scope`/`resource`/`secret`） |
| `description` | `VARCHAR(255)` | 备注 |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | 审计时间 |

### 5.2 `job_definition`（任务定义表）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | UUID |
| `project_group` | `VARCHAR(64)` | 所属项目分组（如 `orders`、`data-sync`、`infra`） |
| `name` | `VARCHAR(128)` | 任务名称 |
| `enabled` | `BOOLEAN` | 是否启用 |
| `schedule_type` | `VARCHAR(20)` | `CRON` / `FIXED_RATE` / `ONCE` |
| `cron_expr` | `VARCHAR(64)` | Spring 6位 Cron（支持秒级，如 `0 0 17 * * MON-FRI`） |
| `interval_sec` | `INTEGER` | `FIXED_RATE` 模式下的间隔秒数 |
| `timezone` | `VARCHAR(64)` | IANA 时区（如 `Europe/Budapest`、`America/New_York`、`Asia/Shanghai`、`UTC`） |
| `executor_type` | `VARCHAR(32)` | `HTTP` |
| `target_config` | `JSONB` | HTTP 执行器配置（`url`, `method`, `headers`, `body`, `expectedStatus`） |
| `credential_id` | `VARCHAR(36)` FK | 关联 `auth_credential.id`（可空） |
| `execution_mode` | `VARCHAR(20)` | `SYNC`（同步等返回）/ `ASYNC_CALLBACK`（202 异步回调） |
| `timeout_sec` | `INTEGER` | 单次执行超时时间（默认 30s，长任务可配 300s+） |
| `max_retries` | `INTEGER` | 失败最大重试次数（默认 0） |
| `retry_backoff_sec` | `INTEGER` | 重试基础退避秒数（指数退避：`base * 2^attempt`） |
| `concurrency_policy` | `VARCHAR(20)` | `FORBID`（上次未结束则跳过）/ `ALLOW` |
| `consecutive_failures` | `INTEGER` | 当前连续失败次数（用于触发告警阈值） |
| `last_run_at` / `next_run_at` | `TIMESTAMPTZ` | 上次触发与下次预计触发时间 |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | 审计时间 |

### 5.3 `job_execution`（执行历史表）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | 即 `runId`（透传给下游 `X-Job-Run-Id`） |
| `job_id` | `VARCHAR(36)` FK | 关联 `job_definition.id`（建复合索引 `(job_id, started_at DESC)`） |
| `trigger_type` | `VARCHAR(20)` | `SCHEDULED` / `MANUAL` / `RETRY` |
| `status` | `VARCHAR(20)` | `RUNNING` / `SUCCEEDED` / `FAILED` / `TIMEOUT` / `SKIPPED` |
| `attempt` | `INTEGER` | 第几次尝试（首次为 1） |
| `http_status` | `INTEGER` | HTTP 响应状态码（HTTP 执行器填充） |
| `response_snippet` | `TEXT` | 响应体截断摘要（最多保留前 4KB，防撑爆数据库） |
| `error_message` | `TEXT` | 异常摘要/堆栈信息 |
| `callback_token_hash` | `VARCHAR(64)` | 异步回调模式下的一次性回调校验哈希 |
| `started_at` / `finished_at` | `TIMESTAMPTZ` | 开始与结束时间 |
| `duration_ms` | `BIGINT` | 执行耗时（毫秒） |

### 5.4 `alert_channel`（告警通道表）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | `VARCHAR(36)` PK | UUID |
| `name` | `VARCHAR(100)` | 通道名称（如 `default-ntfy`） |
| `channel_type` | `VARCHAR(32)` | `NTFY` |
| `config_encrypted` | `TEXT` | 加密 JSON（`serverUrl`, `topic`, `token`, `priority`, `notifyEvents`, `projectGroups`） |
| `enabled` | `BOOLEAN` | 是否启用 |
| `fail_threshold` | `INTEGER` | 连续失败达到 N 次后告警（默认 1） |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | 审计时间 |

### 5.5 `app_user`（用户与角色权限表）
由 Liquibase `00003-app-user.xml` 管理，自动同步 OIDC 登录账号，实现基于角色的访问控制（`ADMIN` / `VIEWER`）及账号启停管理；首个登录用户自动成为 `ADMIN`，后续新用户默认为 `VIEWER`，管理员可在 `/users` 页面调整角色与状态。

### 5.6 `spring_session` & `spring_session_attributes`（会话持久化表）
Spring Session JDBC 标准表结构（由 Liquibase `00002-spring-session.xml` 管理），用于在 PostgreSQL 中持久化 30 天登录态并自动清理过期会话。

---

## 6. 调度引擎与可靠性设计

1. **轻量动态调度注册表（替代厚重的 Quartz 11 张表）**：
   - 启动时从 PostgreSQL 加载所有 `enabled = true` 的 `job_definition`，通过 Spring `ThreadPoolTaskScheduler` + `CronTrigger(cronExpr, ZoneId.of(timezone))` 注册并缓存 `ConcurrentHashMap<String, ScheduledFuture<?>>`。
   - 控制台修改 Cron / 开关 / 删除任务时，立即 `future.cancel(false)` 并按最新配置重新注册，毫秒级热更新。
   - 实际远程 HTTP I/O 投递到 **Java 25 虚拟线程执行器**，调度线程永不被慢接口阻塞。
2. **防并发重叠（`FORBID` 策略）**：
   - 通过内存 `ConcurrentHashMap<String, String>` 防止同一任务重入；抢锁失败记一条 `SKIPPED` 日志，不触发失败告警。
3. **智能重试**：
   - 网络超时、连接异常、HTTP `5xx` 按 `max_retries` + 指数退避重试；
   - HTTP `4xx`（400/401/403/404 属于配置或鉴权错误）默认**不重试**，直接标 `FAILED` 并推送告警。
4. **异步长任务超时兜底**：
   - 后台每分钟扫描处于 `RUNNING` 且超过 `timeout_sec` 仍未收到回调的 `ASYNC_CALLBACK` 记录，自动置为 `TIMEOUT` 并触发告警。
5. **日志自动清理**：
   - 平台内置自我维护任务，定期清理超过 N 天（默认 30 天）的 `job_execution` 历史记录，控制表体积。

---

## 7. 控制台页面与交互规划（Thymeleaf + HTMX + Alpine.js）

整个控制台提供 **5 个一级导航**（桌面左侧边栏 + 移动端底部 Dock），保持高信息密度、极简清爽风格：

1. **概览看板（`/`）**：总任务数、启用/运行数、24h 执行次数与成功率、最近失败列表、即将触发的 5 个任务；未登录时展示极简欢迎页。
2. **任务管理（`/jobs`）**：
   - 按 `project_group` 筛选 + 关键词搜索；
   - 行内 HTMX 快捷开关（启停）、一键「立即执行」按钮（`hx-post` 直接弹出 toast 与 runId 链接）；
   - 新建/编辑表单（Alpine.js 动态切换调度类型与执行模式、实时解析并展示 Cron 接下来 5 次触发时间）。
3. **执行记录（`/executions`）**：
   - 按任务、状态筛选；
   - 支持 HTMX 自动轮询刷新运行中状态（`hx-trigger="every 5s"`）；
   - 点击单条打开详情弹窗，查看 HTTP 状态码、耗时、响应摘要与完整报错。
4. **凭证中心（`/credentials`）**：密钥脱敏展示，支持编辑覆盖与详情页连通性 / Token 获取测试。
5. **告警通道（`/alerts`）**：Ntfy 告警配置（支持事件类型、项目分组与连续失败阈值），详情页支持一键测试推送。

---

## 8. 分阶段实施路线图

- **Phase 1（MVP 核心闭环 · 已完成）**：
  - Liquibase 建表（核心业务表 + `app_user` + Spring Session）+ jOOQ Repository（编译期 Testcontainers PostgreSQL 自动生成 Schema）；
  - 动态调度引擎（Cron + Timezone + 虚拟线程运行器 + 防重入）；
  - `HttpJobExecutor` + 凭证中心（`NONE`、`API_KEY`、`BEARER_TOKEN`、`BASIC_AUTH`）；
  - Web 控制台（Dashboard + 任务 CRUD + 手动触发 + 执行日志查看）。
- **Phase 2（增强鉴权、异步回调、RBAC 与告警运维 · 已完成）**：
  - 凭证中心支持 `OAUTH2_CLIENT_CREDENTIALS`（自动获取并缓存刷新 JWT）与 `HMAC_SHA256` 请求签名；
  - `ASYNC_CALLBACK` 异步长任务回调接口（`POST /api/callbacks/{runId}`）与后台超时扫描兜底；
  - `NtfyAlerter` 失败/超时/恢复通知（支持连续失败阈值、事件类型与项目分组筛选）；
  - 执行日志定期自动清理任务、Spring Session JDBC 持久化、EN/ZH 双语切换与基于 `app_user` 表的 `ADMIN` / `VIEWER` 角色访问控制（含 `/users` 用户管理页与会话权限实时同步）。
- **Phase 3（可选扩展与高可用 · 暂不实现）**：
  - 如有队列投递或多实例部署需求，可按需扩展消息队列执行器与分布式锁。
