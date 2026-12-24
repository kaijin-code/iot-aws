# EdgeFleet IoT

工业设备远程监控与配置平台的个人学习项目（AWS IoT Core）。

- 远端仓库：https://github.com/kaijin-code/iot-aws
- 文档：[docs/PRD.md](docs/PRD.md)、[docs/TECHNICAL-ARCHITECTURE.md](docs/TECHNICAL-ARCHITECTURE.md)、[CONTEXT.md](CONTEXT.md)、[docs/adr/](docs/adr/)
- 分支模型：`develop` 为开发分支，`main` 为基线

## 目录结构

```text
backend/      Go + Gin API / Worker / Migration / Provisioning CLI
frontend/     Next.js + TypeScript + Ant Design
infra/        AWS CDK v2（TypeScript）基础设施
docs/         PRD、技术架构、ADR
simulator/    Go Device Simulator
```

## 本地开发

前置：Go 1.26+、Node.js 20+、PostgreSQL 15（本地 5432 实例）。

### 1. 准备数据库

可创建一个专用角色和库（在 psql 或 pgAdmin 中执行，密码自定）：

```sql
CREATE ROLE edgefleet LOGIN PASSWORD 'edgefleet';
CREATE DATABASE edgefleet OWNER edgefleet;
```

### 2. Backend

```bash
cd backend
export DATABASE_URL="postgres://edgefleet:edgefleet@127.0.0.1:5432/edgefleet?sslmode=disable"
go run ./cmd/migrate up     # 首次/迁移变更后执行
go run ./cmd/api            # 默认监听 :8080
```

环境变量（参考根目录 `.env.example`）：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `DATABASE_URL` | 必填 | PostgreSQL 连接串 |
| `PORT` | `8080` | API 监听端口 |
| `SESSION_TTL` | `12h` | 会话有效期 |
| `SESSION_COOKIE_NAME` | `edgefleet_session` | 会话 Cookie 名 |
| `COOKIE_SECURE` | `false` | V1.0 走 HTTP，保持 false |

种子用户（仅本地开发用，由首个 migration 写入）：

| 用户名 | 密码 | 角色 |
|---|---|---|
| `admin` | `admin123456` | admin（平台管理员） |
| `operator` | `operator123456` | operator（设备运维人员） |
| `viewer` | `viewer123456` | viewer（只读观察者） |

已实现接口：

| Method | Path | 说明 |
|---|---|---|
| GET | `/health` | 健康检查（含数据库 ping） |
| POST | `/api/v1/auth/login` | 登录，成功后下发 HttpOnly + SameSite=Lax 会话 Cookie |
| POST | `/api/v1/auth/logout` | 登出并清除会话 |
| GET | `/api/v1/auth/me` | 当前登录用户（需登录） |
| GET | `/api/v1/devices` | 设备列表：分页 `page`/`pageSize`（默认 1/20，最大 100），筛选 `code`/`name`（模糊）、`deviceType`/`connectionStatus`（精确）；所有角色可读 |
| POST | `/api/v1/devices` | 登记设备（仅 admin）；`deviceCode` 组织内唯一、`thingName` 全局唯一 |
| GET | `/api/v1/devices/{id}` | 设备详情；所有角色可读 |
| PATCH | `/api/v1/devices/{id}` | 修改设备元数据（仅 admin）：`name`/`deviceType`/`vendor`/`model`/`firmwareVersion`；`deviceCode` 与 `thingName` 不可改 |
| POST | `/api/v1/devices/{id}/disable` | 停用设备（仅 admin，幂等），不删除历史数据 |

### 3. AWS IoT Provisioning（W3）

前置：本地已配置 AWS 凭证（`~/.aws/credentials` 与 `~/.aws/config`，区域 `ap-northeast-1`，不需要 aws CLI）。

```bash
cd backend
go run ./cmd/provision policy
# 创建/更新共享设备模板策略 edgefleet-device-template（幂等；W10 起由 AWS CDK EdgeFleetCoreStack 管理）

go run ./cmd/provision device \
  -thing-name ef-sim-temp-001,ef-sim-temp-002,ef-sim-temp-003 \
  -secrets-dir ../.local-secrets
# 每台设备：创建 Thing + 独立 X.509 证书（ACTIVE）→ 关联模板策略 → 证书绑定到 Thing
# 证书/私钥/Amazon Root CA 保存到 .local-secrets/<thingName>/（已 gitignore，不要提交）
```

- 目标目录已存在时会拒绝覆盖，避免误生成新证书。
- Windows 下 NTFS 不体现 POSIX 0600 权限（Linux 上私钥文件为 0600）；请勿把 `.local-secrets/` 拷入镜像或仓库。
- 设备模板策略受 AWS IoT 2048 字符上限约束：`iot:Connect` 用 `${iot:Connection.Thing.ThingName}` 绑定 ClientId，Topic/Shadow 资源用 `${iot:ClientId}`（在该 Connect 约束下等价于设备自身 Thing Name）。

### 4. Go Device Simulator（W4）

```bash
cd simulator
go run ./cmd/simulator -secrets-dir ../.local-secrets -interval 60s
# 默认发现 .local-secrets 下全部设备，并通过 DescribeEndpoint 获取东京数据端点
```

常用参数：
- `-thing-name ef-sim-temp-001,ef-sim-temp-002`：只启动指定设备（默认全部）
- `-interval 60s`：遥测周期；冒烟可用 `-interval 2s -count 2`（每台发 2 条后退出）
- `-disconnect-every 20s`：定期主动断开并自动重连（验证随机退避；重连后 bootId 不变、sequence 连续）
- `-endpoint host`：跳过 DescribeEndpoint，直接指定数据端点

说明：模拟器用每设备独立 X.509 证书 mTLS 连接 8883（Client ID = Thing Name），向 `edgefleet/v1/{thingName}/telemetry` 发布 QoS 1 遥测；工具对 `*.amazonaws.com` 优先走 DoH 解析再直连（仍按原主机名校验证书），解析失败回退系统 DNS。

### 5. 遥测接入与 Worker（W5）

```bash
# 1) 数据库迁移（新增 device_telemetry / device_events）
cd backend && go run ./cmd/migrate up

# 2) AWS 资源（DLQ、主队列 edgefleet-ingest、IoT Rules、规则角色、设备模板策略）由 CDK EdgeFleetCoreStack 管理，见 W10
#    变更后：cd ../infra && npx cdk deploy EdgeFleetCoreStack --require-approval never

# 3) 启动 Worker（消费 SQS → 校验/去重 → 写入 PostgreSQL）
go run ./cmd/worker
```

Worker 环境变量：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `DATABASE_URL` | 必填 | PostgreSQL 连接串 |
| `AWS_REGION` | `ap-northeast-1` | SQS 区域 |
| `SQS_QUEUE_NAME` | `edgefleet-ingest` | 未提供 `SQS_QUEUE_URL` 时按名称查队列 URL |
| `SQS_QUEUE_URL` | 空 | 直接指定队列 URL（可选） |
| `WORKER_MAX_MESSAGES` | `10` | 每次 ReceiveMessage 最大条数（1–10） |
| `WORKER_WAIT_SECONDS` | `20` | 长轮询等待秒数（0–20） |

处理规则：`messageType` 为 `telemetry` / `event`，均由 Rule SQL 注入；非法 JSON、字段校验失败或未知 thingName 会记录结构化日志后删除消息（不入库）；重复 `eventId` 视为幂等成功并删除；数据库临时错误不删除消息，由 SQS 重试，超过 5 次进入 DLQ。遥测表以 `(device_id, event_id)` 与 `(device_id, boot_id, sequence)` 唯一约束兜底。

### 6. 远程配置与 Device Shadow（W6）

```bash
cd backend
go run ./cmd/migrate up      # 新增 config_jobs、outbox_events、device_shadow_snapshots
# config/ack IoT Rule 已包含在 EdgeFleetCoreStack 中（见 W10）
go run ./cmd/api             # 终端 A
go run ./cmd/worker          # 终端 B（SQS 消费 + Outbox 发布）
cd ../simulator && go run ./cmd/simulator -thing-name ef-sim-temp-001 -secrets-dir ../.local-secrets -interval 60s
```

新增 API：

| Method | Path | 说明 |
|---|---|---|
| POST | `/api/v1/devices/{id}/config-jobs` | 创建配置任务（admin/operator）；校验参数范围；设备停用返回 409；同一设备再次提交会把未完成任务置为 `CANCELLED`（被取代） |
| GET | `/api/v1/config-jobs` | 配置任务列表（分页，`deviceId`/`status` 过滤） |
| GET | `/api/v1/config-jobs/{id}` | 配置任务详情 |
| GET | `/api/v1/devices/{id}/shadow` | 查询 Named Shadow `config`（version + state） |

同步流程：API 在同一事务写 `config_jobs` + `outbox_events`；Worker 轮询 outbox → `GetThingShadow` 取当前版本 → `UpdateThingShadow` 写入 `state.desired.config`（版本冲突有限重试）→ 任务 `PENDING → SENT` 并保存 Shadow 快照；模拟器连接后先订阅 5 个 Shadow 响应 Topic 再发布 `get`，收到 `update/delta` 或 `get/accepted` 后校验 revision 与参数范围 → 模拟应用 → 发布 `reported`（config/runtime/configApply）→ 发布 `config/ack`；Worker 消费 `config/ack`（`messageType=config-ack`），按设备 + revision（+ shadowVersion）匹配未完成任务后置为 `APPLIED`/`FAILED`。超时与离线等待等 W7 补齐。

### 7. 配置任务超时与管理（W7）

Worker 内置配置任务超时巡检（`config_jobs.sent_at` 记录下发时间）：

- 仅当设备在线（`connection_status = ONLINE`）且任务 `SENT` 超过 `CONFIG_ACK_TIMEOUT` 未收到匹配 ACK → 标记 `TIMED_OUT`（errorCode `ACK_TIMEOUT`）；
- 设备离线/未知时提交的任务保持 `SENT`，不因时间超时，设备重连应用后 `APPLIED`；
- 同一设备再次提交配置时，未完成任务 → `CANCELLED`；
- 过期/不匹配 ACK 记 `ignored`，不改变任务状态。

Worker 新增环境变量：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `CONFIG_ACK_TIMEOUT` | `120s` | 在线 SENT 后等待 ACK 的超时 |
| `CONFIG_TIMEOUT_SCAN_INTERVAL` | `5s` | 超时巡检周期 |

前端新增/更新（登录后访问）：

- `/devices/[id]/config`：远程配置页（当前 Shadow 状态、Desired 表单提交、最新任务状态轮询；admin/operator 可提交，viewer 只读）
- `/config-jobs`：配置任务列表（状态筛选、分页）
- 设备详情页新增 Shadow 状态与「远程配置」入口；顶栏新增「设备列表 / 配置任务」导航

### 8. 设备在线状态与历史监控（W8）

- 迁移 `000006_device_presence` 为 `devices` 增加 `last_seen_at`、`last_connected_at`、`connection_event_time`。
- `EdgeFleetCoreStack` 包含两条 Lifecycle Rules（`$aws/events/presence/connected/+` 与 `disconnected/+`），注入 `thingName`(topic(5)=ClientId) 与 `messageType=lifecycle`，进入同一入站队列（见 W10）。
- Worker：
  - Lifecycle Events 按事件时间防乱序更新在线状态（connected→`ONLINE`、disconnected→`OFFLINE`），**不写入** `device_events`；
  - 任意有效上行消息（telemetry / event / config-ack）更新 `last_seen_at` 作为心跳；
  - 心跳巡检（`CONNECTION_SCAN_INTERVAL` 默认 10s）：`ONLINE` 且 `max(last_seen_at, connection_event_time)` 超过 `HEARTBEAT_TIMEOUT`（默认 180s）→ 标记 `OFFLINE`；若新心跳晚于最近 Lifecycle 事件则兜底恢复 `ONLINE`；`UNKNOWN` 表示从未收到事件或消息。
- API：`GET /api/v1/devices/{id}/telemetry?from=&to=&page=&pageSize=`（`from`/`to` 为 RFC3339，按 `occurred_at` 过滤，分页，所有登录角色可读）。
- 前端：设备详情页「设备监控」卡片——最新遥测值、最近采集/接收时间、时间范围筛选（1h/24h/7d/全部）与温度/湿度/振动/电压趋势图（内置 SVG 折线，无额外依赖）；在线状态中文标签。

Worker 新增环境变量：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `HEARTBEAT_TIMEOUT` | `180s` | 心跳超时判定离线 |
| `CONNECTION_SCAN_INTERVAL` | `10s` | 在线状态巡检周期 |

### 9. 测试体系与可靠性验证（W9）

单元测试（无外部依赖）：

```bash
cd backend && go test ./...            # integration 包未设置 TEST_DATABASE_URL 时自动跳过
cd simulator && go test ./...
cd frontend && npm run typecheck && npm run build
```

集成测试（真实 PostgreSQL，测试前会重置目标库的 public schema 并跑全部迁移）：

```bash
# 先在本地或 CI 准备一个专用测试库，例如：CREATE DATABASE edgefleet_test;
cd backend
TEST_DATABASE_URL="postgres://postgres:<password>@127.0.0.1:5432/edgefleet_test?sslmode=disable" \
  go test ./internal/integration/ -v
```

覆盖范围：

- 幂等：遥测重复 `eventId`、同 `bootId+sequence` 冲突、事件重复 `eventId` 均不重复入库；
- 配置任务：同事务取代（旧任务 `CANCELLED`、revision 递增、outbox 落库）；停用设备/不存在设备报错；Outbox 跳过被取代任务并写 Shadow 版本与快照；超时巡检（在线 `SENT` 超时→`TIMED_OUT`，离线/未到期不超时）；
- ACK 匹配：`revision` / `shadowVersion` / `configJobId` 任一不匹配或重复 ACK 均 `ignored`；`FAILED` 错误字段留存；
- 乱序：旧 Lifecycle 事件不覆盖新连接状态；心跳兜底超时/恢复（含“断连事件晚于心跳”不被覆盖）；
- 越权与 RBAC：viewer 创建配置任务 403、operator/admin 允许、读接口对只读角色开放；设备策略跨设备发布在 W4 真机实测被拒；
- Outbox 版本冲突有限重试、首次创建 Shadow（不带 version）的单元测试；simulator 的配置合并/校验、遥测生成、重连退避等单测。

CI：`.github/workflows/ci.yml` 的 backend job 启动 PostgreSQL 15 service 并设置 `TEST_DATABASE_URL`，自动执行单元 + 集成测试；simulator 与 frontend job 照常运行。

### 10. AWS CDK 基础设施（W10）

IaC 使用 AWS CDK v2 + TypeScript（见 `docs/adr/0005-iac-aws-cdk-and-deferred-lightsail.md`），位于 `infra/`：

```bash
cd infra
npm install
npx cdk bootstrap aws://770486708290/ap-northeast-1     # 首次执行（已执行，创建 CDKToolkit stack）
npx cdk synth                                           # 本地合成模板，不需要 AWS 凭证
npx cdk deploy EdgeFleetCoreStack --require-approval never
```

- `EdgeFleetCoreStack`（W10 已部署）：SQS 主队列 `edgefleet-ingest` + DLQ `edgefleet-ingest-dlq`（maxReceiveCount=5）、IoT 规则角色 `edgefleet-iot-rule-role`、5 条 IoT Rules（telemetry / events / config-ack / lifecycle connected / lifecycle disconnected）、设备模板策略 `edgefleet-device-template`、CloudWatch Log Group `/edgefleet/v1/app`。
- `EdgeFleetLightsailStack`（仅 synth，**未部署**）：Lightsail 2GB 实例（`small_3_0`，Ubuntu 24.04）+ 静态 IP + 防火墙（80/22 仅放行 `adminCidr` 上下文，当前 `cdk.json` 默认 `0.0.0.0/0`，W11 部署前改为管理员公网 IP）。推迟到 W11 应用部署时再 `npx cdk deploy EdgeFleetLightsailStack --require-approval never`，验收后 `npx cdk destroy EdgeFleetLightsailStack`。
- 清理：`npx cdk destroy EdgeFleetCoreStack`（会删除队列、规则、模板策略等，先停 Worker 与模拟器）。
- CDK 状态由 CloudFormation Stack 管理，无本地 state 文件；`infra/cdk.out/` 已 gitignore。

### 11. Frontend

```bash
cd frontend
npm install
API_INTERNAL_URL=http://127.0.0.1:8080 npm run dev   # http://localhost:3000
```

- `/api/*` 与 `/health` 由 Next.js rewrites 代理到 `API_INTERNAL_URL`（默认 `http://127.0.0.1:8080`）。
- 页面：`/login`（登录）、`/devices`（设备列表：筛选/分页/登记/编辑/停用）、`/devices/[id]`（设备详情）。

### 12. 测试与 CI 命令

```bash
cd backend && go vet ./... && go test ./... && go build ./...
cd simulator && go vet ./... && go test ./... && go build ./...
cd frontend && npm run typecheck && npm run build
```

`.github/workflows/ci.yml` 在 push/PR 到 `main`、`develop` 时执行以上检查。
