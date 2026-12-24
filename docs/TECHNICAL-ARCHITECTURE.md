# EdgeFleet IoT — 技术架构设计文档（TAD）

| 项目 | 内容 |
|---|---|
| 项目名称 | EdgeFleet IoT |
| 文档版本 | V1.0 |
| 文档状态 | MVP 技术基线 |
| 目标区域 | AWS Tokyo（`ap-northeast-1`） |
| 架构风格 | 模块化单体 + 独立 Worker + 云托管 IoT 接入 |
| 后端 | Go + Gin + AWS SDK for Go v2 |
| 前端 | Next.js + TypeScript + Ant Design |
| 数据库 | PostgreSQL |
| 设备通信 | MQTT over TLS、QoS 1 |
| 设备身份 | 每设备独立 X.509 证书 |
| 状态同步 | AWS IoT Device Shadow（Named Shadow: `config`） |
| 交付周期 | 12 周 |
| 成本目标 | 3 个月总预算 50 美元以内（约人民币 360 元），实际按账单核验 |

---

## 1. 架构目标与原则

### 1.1 架构目标

1. 建立安全、可验证的工业设备接入链路。
2. 通过 AWS IoT Core MQTT Broker 接收设备遥测和事件。
3. 通过 Device Shadow 实现云端期望状态与设备实际状态同步。
4. 通过 IoT Rules、SQS 和 Go Worker 解耦设备消息接入与业务处理。
5. 使用 PostgreSQL 保存设备元数据、遥测历史、配置任务和事件记录。
6. 通过 AWS CDK、Docker Compose 和 GitHub Actions 完成基础设施与应用交付。
7. 在单台低规格 Lightsail 实例和小规模模拟设备下控制成本。

### 1.2 架构原则

- **模块化单体优先：** 不拆分微服务，API 与 Worker 是两个运行进程，共享领域模块。
- **设备身份唯一：** 每台设备使用独立 Thing、Client ID 和 X.509 证书。
- **权限最小化：** 设备只访问自身所需 Topic 和 Shadow。
- **状态与事件分离：** Shadow 保存期望/报告状态，遥测历史保存在 PostgreSQL。
- **配置与命令分离：** 持续配置用 Shadow，一次性命令使用单独命令通道。
- **异步消费幂等：** MQTT QoS 1 和 SQS Standard Queue 都需要处理重复投递。
- **可恢复：** 设备重连后订阅并读取 Shadow，恢复最新 Desired。
- **成本优先：** 初版不使用 RDS、ECS、NAT Gateway、Timestream 和 IoT SiteWise。

---

## 2. 系统上下文与总体架构

### 2.1 C4 Context

```mermaid
flowchart LR
    Operator[运维人员] --> Web[EdgeFleet Web]
    Admin[平台管理员] --> Web
    Web --> API[Go API]
    API --> AWSIoT[AWS IoT Core]
    Device[Go Device Simulator] <-->|MQTT over TLS| AWSIoT
    AWSIoT --> Rules[IoT Rules Engine]
    Rules --> SQS[Amazon SQS Standard]
    SQS --> Worker[Go Worker]
    API --> DB[(PostgreSQL)]
    Worker --> DB
    API --> Shadow[Device Shadow API]
    Shadow <--> AWSIoT
    API --> CW[CloudWatch]
    Worker --> CW
```

### 2.2 逻辑架构

```text
Web Browser
  |
  | HTTP
  v
Caddy Reverse Proxy
  |--------------------------|
  v                          v
Next.js Web                 Go API
                               |
                +--------------+---------------+
                |              |               |
                v              v               v
           PostgreSQL     AWS IoT Data      AWS S3
                           Plane API       (optional files)
                               |
                               v
                        Device Shadow
                               ^
                               |
Go Device Simulator -- MQTT/TLS --> AWS IoT Core
                                      |
                                      v
                                 IoT Rules
                                      |
                                      v
                                SQS Standard
                                      |
                                      v
                                  Go Worker
                                      |
                                      v
                                PostgreSQL
```

### 2.3 架构边界

| 组件 | 负责内容 | 不负责内容 |
|---|---|---|
| Next.js | 页面、表单、图表、API 调用 | 设备证书私钥、AWS 管理密钥、核心业务规则 |
| Go API | 用户认证、设备管理、Shadow 更新、查询、配置任务 | 长时间运行的消息消费 |
| Go Worker | SQS 消费、遥测入库、事件处理、配置 ACK、Outbox 发布 | Web 请求处理 |
| Device Simulator | MQTT 连接、遥测生成、Shadow 同步、配置模拟应用 | 业务数据库直接访问 |
| AWS IoT Core | 设备认证、MQTT Broker、Shadow、Rules | 历史遥测数据库 |
| SQS | 缓冲和投递异步消息 | 顺序保证、业务幂等 |
| PostgreSQL | 业务主数据、遥测、任务、事件 | MQTT Broker |
| AWS CDK | 管理云基础设施（CloudFormation） | 存储设备私钥和应用运行数据 |

---

## 3. 技术栈与运行组件

| 层次 | 技术 | 备注 |
|---|---|---|
| Frontend | Next.js + TypeScript | App Router |
| UI | Ant Design | 管理后台 |
| Backend | Go + Gin | REST API |
| AWS SDK | AWS SDK for Go v2 | IoT Data Plane、SQS、CloudWatch 等 |
| Database | PostgreSQL | V1.0 不引入时序数据库 |
| Migration | golang-migrate | 版本化 SQL Migration |
| IoT Protocol | MQTT 3.1.1 over TLS（按所选 AWS SDK/客户端支持） | QoS 0/1，业务遥测使用 QoS 1 |
| Device Authentication | X.509 mutual TLS | 每设备独立证书 |
| Device State | AWS IoT Device Shadow | Named Shadow `config` |
| Message Routing | AWS IoT Rules | telemetry/events/ack → SQS |
| Async Queue | SQS Standard + DLQ | 接受重复与乱序 |
| Container | Docker | Go API、Worker、Web、PostgreSQL |
| Compose | Docker Compose | 单机编排 |
| Reverse Proxy | Caddy | HTTP 入口与路由（V1.0 无 HTTPS） |
| IaC | AWS CDK v2（TypeScript） | Lightsail、SQS、IoT Rules/Policy、IAM、CloudWatch |
| CI/CD | GitHub Actions | 测试、构建、推送 GHCR、部署 |
| Logs | Docker stdout + CloudWatch Logs | 按成本控制保留期 |

版本原则：Go、Node.js、Next.js、PostgreSQL、aws-cdk-lib 和 Docker 基础镜像版本在代码中固定；升级通过 PR 验证，不使用漂移的 `latest` 作为生产依赖版本。

---

## 4. 部署架构

### 4.1 AWS Region

```text
Region: ap-northeast-1
Region Name: Asia Pacific (Tokyo)
```

V1.0 单 Region 部署，不实现跨 Region 灾备。

### 4.2 Lightsail 应用主机

初始建议使用 Linux/Unix、带公有 IPv4 的 Lightsail 2GB 套餐。AWS 当前公开价格表列出的套餐为 2 vCPU、2GB 内存、60GB SSD、3TB 数据传输额度，标价 USD 12/月；实际账单还需核对税费、汇率和区域适用情况。

容器部署：

```text
Lightsail Ubuntu
|
+-- caddy
+-- frontend (Next.js)
+-- api (Go Gin)
+-- worker (Go)
+-- postgres
```

端口原则：

- 公网仅开放 TCP 80（V1.0 无 HTTPS），且 80 仅允许管理员固定公网 IP 访问。
- SSH 22 仅允许管理员固定公网 IP。
- Next.js、Go API、PostgreSQL 不直接映射公网端口。
- PostgreSQL 只暴露给 Docker 内部网络。
- 设备模拟器运行在开发者本地电脑，不放在 2GB Lightsail 主机上。

2GB 主机内存有限：不部署 Redis；控制 PostgreSQL 连接池和容器内存；Web 镜像通过 GitHub Actions 预先构建，云主机只拉取镜像；避免在主机上运行大型构建任务。

### 4.3 Docker Compose 服务

| Service | 运行角色 | Network | Port |
|---|---|---|---|
| caddy | HTTP 入口（V1.0 无 HTTPS） | edgefleet-net | 80 公网（限管理员 IP） |
| frontend | Next.js | edgefleet-net | 内部 3000 |
| api | Go API | edgefleet-net、backend-net | 内部 8080 |
| worker | SQS 消费和后台任务 | backend-net | 无公网端口 |
| postgres | 业务数据库 | backend-net | 内部 5432 |

持久化卷：

- `postgres_data`：PostgreSQL 数据。
- Caddy 数据目录：V1.0 不使用域名与自动证书，无需持久化。

应用容器以非 root 用户运行；生产密钥通过主机受限文件或受控 Secret 注入，不写入镜像。

### 4.4 Web 访问方式（静态 IP + HTTP）

V1.0 不申请域名，Web 控制台通过 Lightsail 静态公网 IP + HTTP 访问（`http://<static-ip>`），由 Caddy 作为 HTTP 反向代理。HTTP 下 Cookie 不启用 `Secure`，会话 Cookie 使用 `HttpOnly` 与 `SameSite=Lax`；为缓解明文传输风险，Lightsail 防火墙仅允许管理员固定公网 IP 访问 80 端口。后续版本如需公网 HTTPS，再购买域名并由 Caddy 自动签发证书（见 `docs/adr/0004-ip-http-web-access.md`）。

---

## 5. 设备身份与 Provisioning 架构

### 5.1 资源关系

```text
AWS IoT Thing
  |
  +-- Thing Name: ef-sim-temp-001
  |
  +-- X.509 Certificate (unique per device)
  |
  +-- Device Template Policy (shared, Thing Policy Variables)
  |
  +-- Named Shadow: config
```

MQTT Client ID 必须与 Thing Name 一致，避免同一 Client ID 的新连接挤掉旧连接。

### 5.2 Provisioning 流程

V1.0 使用本地管理员脚本执行设备注册，不将私钥生成和交付放进普通 Web API。

实现方式：Go 程序（`backend/cmd/provision`），使用 AWS SDK for Go v2，无需 aws CLI，在开发者本机运行。脚本职责：

1. 调用 AWS IoT 控制面 API 创建 Thing。
2. 创建或注册 X.509 证书。
3. 将证书关联到共享设备模板策略（W10 起由 AWS CDK `EdgeFleetCoreStack` 管理；此前由 `provision policy` 子命令幂等引导创建/更新）。
4. 将证书和 Thing 关联。
5. 将证书、私钥、Amazon Root CA 保存到本地设备目录。
6. 输出可登记到 Web 平台的 Thing Name、Certificate ID 和 ARN。

目录示例：

```text
.local-secrets/
  ef-sim-temp-001/
    certificate.pem.crt
    private.pem.key
    AmazonRootCA1.pem
```

安全要求：

- `.local-secrets/` 必须加入 `.gitignore`。
- 私钥文件权限设为当前用户可读写，禁止其他用户访问。
- 私钥不得进入 Docker Build Context、镜像、IaC/CloudFormation 参数、数据库和 CI 日志。
- Provisioning 脚本不能打印私钥内容。
- 设备停用时先停用证书，再清理 Thing 关联；删除资源前确认是否需要保留历史数据。

### 5.3 设备策略边界

所有设备共用一个设备模板策略（IoT Policy），权限通过 Thing Policy Variables 限定到设备自身；策略由 AWS CDK 管理（W3–W9 由 `provision policy` 子命令幂等引导，W10 交由 CDK `EdgeFleetCoreStack` 管理），Provisioning 只负责把新证书 attach 到策略。最小权限要求：

- 仅允许使用该设备的 Thing Name 作为 MQTT Client ID。
- 仅允许发布本设备 telemetry、events、config ACK。
- 仅允许访问本设备 Named Shadow `config` 所需的 get/update Topic。
- 仅允许订阅本设备 Shadow 的 delta、accepted、rejected 响应 Topic。
- 不允许访问其他设备 Thing、Topic 或 Shadow。
- 不授予 Thing Registry、证书管理或 IAM 管理权限。

IoT Policy 使用 Thing Policy Variables（`iot:Connect` 资源用 `${iot:Connection.Thing.ThingName}`，限定 ClientId 必须等于 Thing Name）与 `${iot:ClientId}` 拼接明确的 Topic ARN/Topic Filter ARN（IoT Policy 文档上限 2048 字符，Topic 资源使用在该 Connect 约束下等价的 ClientId 变量）；不订阅宽泛的 Shadow `/#`。设备端 `Publish`、`Subscribe`、`Receive` 对应不同授权动作，不能只配置其中一类。

### 5.4 后端 AWS 身份

Lightsail 不应被假定自动具备 EC2 Instance Profile。V1.0 如果运行在 Lightsail，可使用专门的最小权限 IAM 身份，通过仅 root 可读的主机凭证文件注入 API/Worker；该凭证不得进入前端和 GitHub 仓库。清理项目时撤销该身份凭证。

后端需要的权限按功能拆分：

- API：`iot:DescribeEndpoint`（如需发现 Data ATS Endpoint）、`iot:GetThingShadow`、`iot:UpdateThingShadow`，以及设备管理需要的最少控制面操作。
- Worker：SQS 接收/删除/属性读取、必要的数据库访问和日志写入。
- IoT Rule：独立 IAM Role，只授予指定 SQS Queue 的 `sqs:SendMessage`。

若后续迁移至 EC2，可改为 Instance Profile/Role 和短期凭证。

---

## 6. MQTT Topic 与消息规范

### 6.1 命名规则

自定义 Topic 前缀：

```text
edgefleet/v1/{thingName}/{messageType}
```

命名要求：

- 全部使用小写和连字符。
- `thingName` 不包含 `/`。
- Topic 结构按版本管理。
- 设备发布时必须使用精确 Topic，不发布到通配符 Topic。
- MQTT QoS 1 允许重复消息，Payload 必须包含唯一 `eventId`。

### 6.2 自定义 Topic

| Topic | 方向 | QoS | 用途 |
|---|---|---:|---|
| `edgefleet/v1/{thingName}/telemetry` | Device → Cloud | 1 | 遥测数据 |
| `edgefleet/v1/{thingName}/events` | Device → Cloud | 1 | 设备事件 |
| `edgefleet/v1/{thingName}/config/ack` | Device → Cloud | 1 | 配置应用结果 |
| `edgefleet/v1/{thingName}/diagnostics` | Device → Cloud | 0/1 | 诊断信息，V1.0 可选 |

不存在独立 heartbeat 消息与 Topic；任意有效上行消息（telemetry、events、config ACK）即视为心跳。

### 6.3 Telemetry Payload

```json
{
  "schemaVersion": 1,
  "eventId": "uuid",
  "bootId": "uuid",
  "sequence": 1001,
  "deviceTime": "2026-12-22T09:00:00Z",
  "metrics": {
    "temperatureC": 65.5,
    "humidityPct": 45.2,
    "vibrationMmS": 1.5,
    "voltageV": 220.5
  },
  "status": {
    "operatingState": "running"
  }
}
```

字段规则：

- `eventId`：每条事件全局唯一 UUID。
- `bootId`：模拟器每次启动生成新 UUID。
- `sequence`：在同一 `bootId` 内递增。
- `deviceTime`：设备采集时间，不能作为唯一可信排序依据。
- `receivedAt`：由云端 Worker 写入，不信任设备自报值。
- Payload 控制在 5 KB 以内。

### 6.4 Events Payload

```json
{
  "schemaVersion": 1,
  "eventId": "uuid",
  "eventType": "DEVICE_ERROR",
  "severity": "WARNING",
  "deviceTime": "2026-12-22T09:10:00Z",
  "details": {
    "errorCode": "SENSOR_TIMEOUT",
    "message": "Temperature sensor response timeout"
  }
}
```

### 6.5 Config ACK Payload

```json
{
  "schemaVersion": 1,
  "eventId": "uuid",
  "configJobId": "uuid",
  "revision": 12,
  "shadowVersion": 18,
  "status": "APPLIED",
  "appliedAt": "2026-12-22T09:11:00Z"
}
```

失败 ACK 必须提供 `errorCode` 和 `errorMessage`，但不得包含密钥或敏感信息。设备未持有配置任务 ID 时可省略 `configJobId`，Worker 以 `thingName` + `revision`（以及已记录的 `shadowVersion`）匹配当前未完成的配置任务。

### 6.6 Device Shadow Topics

V1.0 使用 Named Shadow：`config`。

Shadow Topic Prefix：

```text
$aws/things/{thingName}/shadow/name/config
```

设备实际使用的 Topic：

| Topic | 操作 |
|---|---|
| `.../get` | 发布空消息，请求当前 Shadow |
| `.../get/accepted` | 获取成功响应 |
| `.../get/rejected` | 获取失败响应 |
| `.../update` | 发布 Desired 或 Reported 更新 |
| `.../update/accepted` | 更新成功响应 |
| `.../update/rejected` | 更新失败响应 |
| `.../update/delta` | 接收 Desired 与 Reported 差异 |
| `.../update/documents` | 可选：接收完整文档变化 |

设备必须先订阅所需响应 Topic，再发布 Get/Update 请求，避免丢失请求响应。

不订阅宽泛的 Shadow `/#` Topic Filter，只订阅所需的精确 Topic。

### 6.7 IoT Rules

队列拓扑：所有 Rule 写入同一个 Standard Queue `edgefleet-ingest`，并配置一个 DLQ 与 Redrive Policy。每条 Rule SQL 注入常量字段 `messageType`，Worker 按 `messageType` 分发（telemetry / event / config-ack / lifecycle）。

Telemetry Rule 示例：

```sql
SELECT *, topic(3) AS thingName, 'telemetry' AS messageType
FROM 'edgefleet/v1/+/telemetry'
```

Events Rule 示例：

```sql
SELECT *, topic(3) AS thingName, 'event' AS messageType
FROM 'edgefleet/v1/+/events'
```

Config ACK Rule 示例：

```sql
SELECT *, topic(3) AS thingName, 'config-ack' AS messageType
FROM 'edgefleet/v1/+/config/ack'
```

Lifecycle Event Rules 示例（connected 与 disconnected 各一条，thingName 取 clientId）：

```sql
SELECT *, topic(5) AS thingName, 'lifecycle' AS messageType
FROM '$aws/events/presence/connected/+'
```

```sql
SELECT *, topic(5) AS thingName, 'lifecycle' AS messageType
FROM '$aws/events/presence/disconnected/+'
```

Lifecycle Events 只更新设备在线状态，不写入 `device_events` 表；`device_events` 只保存设备通过 events Topic 自行发布的事件。

SQS Action 仅使用 Standard Queue。AWS IoT Rules 的 SQS Action 不支持 FIFO Queue，而且 Rule Engine 触发的 SQS 消息不保证顺序，因此 Worker 必须幂等且容忍乱序。

---

## 7. Device Shadow 规范

### 7.1 Shadow 用途

Shadow 只保存设备最新配置与当前报告状态，不保存高频历史遥测、不作为命令队列、不作为历史记录的唯一来源。

### 7.2 Named Shadow

```text
shadowName = config
```

### 7.3 Shadow 文档示例

```json
{
  "state": {
    "desired": {
      "config": {
        "schemaVersion": 1,
        "revision": 12,
        "samplingIntervalSec": 30,
        "temperatureHighC": 75.0,
        "vibrationHighMmS": 3.5,
        "operatingMode": "normal"
      }
    },
    "reported": {
      "config": {
        "schemaVersion": 1,
        "revision": 11,
        "samplingIntervalSec": 60,
        "temperatureHighC": 80.0,
        "vibrationHighMmS": 5.0,
        "operatingMode": "normal"
      },
      "runtime": {
        "status": "running",
        "firmwareVersion": "sim-0.1.0",
        "uptimeSec": 3600
      },
      "configApply": {
        "status": "applied",
        "appliedRevision": 11,
        "appliedAt": "2026-12-22T09:00:00Z"
      }
    }
  }
}
```

### 7.4 Desired 参数

| 字段 | 类型 | 默认值 | 校验 |
|---|---|---:|---|
| `schemaVersion` | integer | 1 | 当前版本必须为 1 |
| `revision` | integer | 1 | 单设备单调递增 |
| `samplingIntervalSec` | integer | 60 | 5～3600 |
| `temperatureHighC` | number | 80 | 0～150 |
| `vibrationHighMmS` | number | 5 | 0～50 |
| `operatingMode` | string | `normal` | `normal`、`eco`、`maintenance` |

校验必须在 Go API 和设备模拟器两端实施。

### 7.5 Reported 参数

| 字段 | 说明 |
|---|---|
| `config` | 设备真实应用的配置 |
| `runtime.status` | 设备运行状态 |
| `runtime.firmwareVersion` | 模拟固件版本 |
| `runtime.uptimeSec` | 运行时长 |
| `configApply.status` | 最近一次配置应用结果 |
| `configApply.appliedRevision` | 已应用配置版本 |
| `configApply.appliedAt` | 应用时间 |

设备只能在真实应用配置后更新 Reported，不能简单复制 Desired。

### 7.6 版本模型

系统维护两种版本：

- AWS Shadow `version`：由 AWS IoT Shadow 服务维护，用于文档并发控制。
- 业务 `revision`：由 EdgeFleet 维护，用于识别一次配置变更。

Go API 更新 Shadow 时传入已知 Shadow Version；版本冲突时先读取最新 Shadow，再合并本次变更并有限重试。V1.0 每台设备最多一个未完成配置任务：同一设备再次提交新配置时，旧任务自动置为 CANCELLED（被新任务取代），新任务以递增 revision 覆盖 Desired；设备在线且进入 SENT 后 120 秒内未收到匹配 ACK 记为 TIMED_OUT；设备离线期间提交的任务不因时间超时，保持 SENT 等待设备重连应用；不提供手动取消接口。

设备收到 Delta 后：

1. 校验消息 Thing/设备身份与 Shadow Topic。
2. 校验业务 revision 大于本地已应用 revision。
3. 校验配置参数范围。
4. 模拟应用配置。
5. 发布 Reported 更新。
6. 发布 Config ACK。
7. 若失败则 Reported 反映实际状态，ACK 标记失败并带错误码。

设备重连流程：先订阅 `delta`、`get/accepted`、`get/rejected`、`update/accepted`、`update/rejected`，再发布 `get`；处理返回的当前 Shadow 和未完成 Delta。

### 7.7 一次性命令

设备重启、自检、清缓存等一次性指令不放入持久化 Desired 配置字段。后续如实现，使用独立命令 Topic 和 `commandId`、过期时间、执行 ACK、幂等处理。

---

## 8. 数据库设计

### 8.1 ER 关系

```mermaid
erDiagram
    ORGANIZATIONS ||--o{ USERS : has
    ORGANIZATIONS ||--o{ DEVICES : owns
    USERS ||--o{ USER_ROLES : has
    ROLES ||--o{ USER_ROLES : grants
    DEVICES ||--o{ DEVICE_CREDENTIALS : has
    DEVICES ||--o{ DEVICE_TELEMETRY : emits
    DEVICES ||--o{ CONFIG_JOBS : receives
    DEVICES ||--o{ DEVICE_EVENTS : emits
    DEVICES ||--o{ DEVICE_SHADOW_SNAPSHOTS : snapshots
```

### 8.2 核心表

| 表名 | 用途 | 关键字段 |
|---|---|---|
| `organizations` | 企业/组织 | `id`, `name`, `code`, `status` |
| `users` | 用户 | `id`, `organization_id`, `username`, `password_hash`, `status` |
| `roles` | 角色 | `id`, `code`, `name` |
| `user_roles` | 用户角色关系 | `user_id`, `role_id` |
| `devices` | 设备主数据 | `id`, `organization_id`, `device_code`, `name`, `device_type`, `vendor`, `model`, `firmware_version`, `thing_name`, `connection_status`, `status` |
| `device_credentials` | 证书元数据 | `id`, `device_id`, `certificate_id`, `certificate_arn`, `status` |
| `device_telemetry` | 历史遥测 | `id`, `device_id`, `event_id`, `boot_id`, `sequence`, `occurred_at`, `received_at`, `metrics` |
| `device_events` | 设备事件 | `id`, `device_id`, `event_id`, `event_type`, `severity`, `payload` |
| `config_jobs` | 配置任务 | `id`, `device_id`, `revision`, `desired_config`, `shadow_version`, `status` |
| `device_shadow_snapshots` | Shadow 快照 | `id`, `device_id`, `shadow_name`, `shadow_version`, `desired_state`, `reported_state` |
| `outbox_events` | 事务 Outbox | `id`, `aggregate_type`, `aggregate_id`, `event_type`, `payload`, `status` |

V1.0 不建 `sites`、`areas`、`device_groups`、`alerts`、`audit_logs` 表（见 ADR-0002）；`device_events` 只存设备通过 events Topic 自报的事件，不存 Lifecycle Events。

### 8.3 遥测表字段

建议第一版采用结构化列，避免所有指标都塞在 JSONB 中：

```sql
CREATE TABLE device_telemetry (
    id BIGSERIAL PRIMARY KEY,
    organization_id UUID NOT NULL,
    device_id UUID NOT NULL,
    event_id UUID NOT NULL,
    boot_id UUID NOT NULL,
    sequence BIGINT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    temperature_c NUMERIC(8,2),
    humidity_pct NUMERIC(8,2),
    vibration_mm_s NUMERIC(8,3),
    voltage_v NUMERIC(8,2),
    operating_state VARCHAR(32),
    raw_payload JSONB,
    CONSTRAINT uq_telemetry_event UNIQUE (device_id, event_id),
    CONSTRAINT uq_telemetry_sequence UNIQUE (device_id, boot_id, sequence)
);

CREATE INDEX idx_telemetry_device_time
    ON device_telemetry(device_id, occurred_at DESC);

CREATE INDEX idx_telemetry_org_time
    ON device_telemetry(organization_id, occurred_at DESC);
```

Migration 中还应为外键、枚举约束和查询字段增加必要约束。生产环境应评估按时间分区；V1.0 小数据量不需要提前引入分区框架。

### 8.4 幂等与乱序

- MQTT QoS 1 可能重复投递。
- SQS Standard Queue 采用至少一次投递语义，消息可能重复或乱序。
- `event_id` 唯一约束用于防重复入库。
- `boot_id + sequence` 用于识别同一次模拟器启动内的消息顺序。
- 历史遥测允许迟到记录插入，但最新设备摘要不能被更旧的数据覆盖。
- 设备连接事件按连接状态事件时间/版本进行防乱序处理。

### 8.5 数据保留

- 遥测：MVP 建议保留 30 天；可根据磁盘和备份成本调整。
- 配置任务：保留状态和关键结果。
- Shadow 快照：只保存关键配置变更快照。
- 日志：CloudWatch 3～7 天；主机日志按轮转策略清理。

---

## 9. 关键业务数据流

### 9.1 遥测数据流

```mermaid
sequenceDiagram
    participant D as Go Simulator
    participant I as AWS IoT Core
    participant R as IoT Rule
    participant Q as SQS Standard
    participant W as Go Worker
    participant DB as PostgreSQL
    D->>I: Publish telemetry (QoS 1)
    I->>R: Match Topic Rule
    R->>Q: SendMessage
    Q->>W: ReceiveMessage
    W->>W: Validate + deduplicate
    W->>DB: Insert telemetry
    DB-->>W: Commit
    W->>Q: DeleteMessage
```

处理约束：消息只有在 DB 事务提交成功后才删除 SQS 消息。数据库冲突若是 eventId 重复，视为幂等成功；临时错误不删除消息，等待重试；不可恢复消息超过重试次数进入 DLQ。

### 9.2 Device Shadow 配置流

```mermaid
sequenceDiagram
    participant UI as Next.js
    participant API as Go API
    participant DB as PostgreSQL
    participant O as Outbox Publisher
    participant S as AWS Shadow
    participant D as Device Simulator
    participant Q as SQS
    participant W as Go Worker
    UI->>API: Update desired config
    API->>DB: Transaction: create config job + outbox event
    DB-->>API: Commit
    API-->>UI: Return jobId (PENDING)
    O->>DB: Read pending outbox
    O->>S: UpdateThingShadow (expected version)
    S-->>O: Accepted + new version
    O->>DB: Mark job SENT, outbox published
    S-->>D: Publish Delta
    D->>D: Validate and apply config
    D->>S: Update reported state
    D->>Q: Publish config ACK (config/ack Topic)
    Q->>W: Receive ACK message
    W->>DB: Mark config job APPLIED/FAILED
    UI->>API: Poll config job status
    API-->>UI: Final result
```

**关键实现说明：** 配置任务记录（`config_jobs`）和 outbox 事件记录（`outbox_events`）在同一个 PostgreSQL 事务中创建；Outbox Publisher 再调用 AWS Shadow API。跨 AWS API 与 PostgreSQL 不存在分布式事务，因此必须用 Outbox、重试和幂等来处理部分成功。

V1.0 限制每台设备最多一个未完成配置任务。同一设备再次提交新配置时，旧任务自动置为 CANCELLED（被取代），新任务以递增 revision 覆盖 Desired；设备在线且进入 SENT 后 120 秒内未收到匹配 ACK 记为 TIMED_OUT，设备离线期间提交的任务不因时间超时，保持 SENT 等待设备重连应用；不提供手动取消接口（见 `docs/adr/0003-config-job-timeout-and-supersede.md`）。

### 9.3 设备生命周期流

AWS IoT Core Lifecycle Events（connected/disconnected）通过 IoT Rules 路由到同一入站队列（`messageType=lifecycle`），Worker 更新设备连接状态；Lifecycle Events 不写入 `device_events` 表。心跳定义为该设备任意有效上行消息（telemetry、events、config ACK），连续 180 秒（3 个遥测周期）无心跳可作为离线兜底判定。不应将“最近收到遥测”简单等同于 MQTT 连接状态。

Lifecycle Event 可能重复或乱序，因此需保存事件时间、连接版本或可用的会话标识，避免旧断开事件覆盖较新的连接事件。

---

## 10. API 设计约定

统一前缀：`/api/v1`。

### 10.1 主要 API

| Method | Path | 用途 |
|---|---|---|
| POST | `/auth/login` | 登录 |
| POST | `/auth/logout` | 退出 |
| GET | `/devices` | 设备列表 |
| POST | `/devices` | 登记设备 |
| GET | `/devices/{id}` | 设备详情 |
| PATCH | `/devices/{id}` | 修改设备元数据 |
| POST | `/devices/{id}/disable` | 停用设备 |
| GET | `/devices/{id}/telemetry` | 历史遥测查询 |
| GET | `/devices/{id}/shadow` | 查询 Shadow |
| POST | `/devices/{id}/config-jobs` | 创建配置任务 |
| GET | `/config-jobs/{id}` | 查询配置任务 |
| GET | `/config-jobs` | 配置任务列表 |

V1.0 不提供告警与设备事件查询接口（对应页面已裁剪，见 ADR-0002）。

### 10.2 API 约定

- JSON 请求和响应。
- 统一错误码和错误结构。
- 列表接口统一分页和筛选。
- 时间统一使用 UTC RFC 3339。
- 所有设备资源操作都校验组织权限。
- 配置任务 API 返回 `jobId`，实际执行状态异步更新。
- 不提供允许浏览器直接使用 AWS 管理凭证的接口。

---

## 11. 安全架构

### 11.1 设备安全

- 每设备独立 X.509 证书。
- TLS 双向认证。
- 设备验证 AWS IoT 服务端证书。
- MQTT Client ID 绑定 Thing Name。
- IoT Policy 使用 Thing Policy Variables 或等价的设备范围约束。
- 设备不能读取其他设备 Shadow。
- 证书泄露时可单独撤销设备证书。

### 11.2 Web 与 API 安全

- V1.0 Web 通过公网 IP + HTTP 访问（见 §4.4），以 Lightsail 防火墙限定来源 IP；HTTPS 推迟到后续版本。
- 密码采用 bcrypt 或 Argon2id 等适用的密码哈希。
- Cookie 使用 HttpOnly、SameSite 属性（HTTP 下不启用 Secure）；涉及 Cookie 的状态变更请求实施 CSRF 防护。
- API 执行 RBAC 和组织范围校验。
- 配置变更记录操作者、时间、目标设备、旧值/新值摘要和结果。
- 不把 AWS 密钥、设备私钥或完整证书敏感材料写入日志。

### 11.3 AWS 权限安全

- Root 用户仅用于账户管理，不用于应用运行。
- IoT Rule 使用独立 IAM Role，仅允许发送到指定 SQS Queue。
- Go API 使用最小权限身份更新和读取目标 Shadow。
- Worker 只获取所需队列和日志权限。
- Lightsail 主机凭证文件由 root 管理、只读挂载给需要的容器。
- IaC 产物（`cdk.out/`）不进入 Git；CDK 状态由 CloudFormation 管理。
- 对管理密钥设置轮换与清理流程。

---

## 12. 可观测性与运维

### 12.1 日志

统一 JSON 日志，至少包含：

- timestamp
- level
- service
- trace_id / request_id
- organization_id（非敏感 ID）
- device_id / thing_name
- event_id
- config_job_id
- error_code

禁止记录私钥、访问密钥、完整认证 Token。

### 12.2 关键指标

| 指标 | 说明 |
|---|---|
| connected_devices | 当前在线设备数 |
| telemetry_received_total | 接收遥测总数 |
| telemetry_persisted_total | 成功入库总数 |
| telemetry_duplicate_total | 重复消息数 |
| telemetry_invalid_total | 无效消息数 |
| sqs_oldest_message_age | 队列最老消息年龄 |
| sqs_dlq_messages | DLQ 消息数 |
| shadow_update_success_total | Shadow 更新成功数 |
| shadow_update_conflict_total | Shadow 版本冲突数 |
| config_job_failed_total | 配置任务失败数 |
| device_offline_total | 设备离线事件数 |

### 12.3 故障排查路径

- MQTT 连接失败：检查证书状态、CA、端点、客户端时间、Client ID 和 IoT Policy。
- Publish 被拒绝：检查设备 Topic ARN 与 `iot:Publish` 权限。
- Subscribe 无消息：检查 `iot:Subscribe` Topic Filter ARN 和 `iot:Receive` Topic ARN。
- Shadow 更新失败：查看 `update/rejected`、HTTP 状态、Shadow Version 和文档大小。
- SQS 没消息：检查 Rule SQL、Rule Enabled 状态、IoT Rule IAM Role 和 Queue Policy。
- Worker 不处理：检查队列权限、Visibility Timeout、DLQ、日志和消息格式。
- 设备状态错误：检查 Lifecycle Event 时间、重复事件和心跳逻辑。

---

## 13. AWS CDK 与 CI/CD

### 13.1 CDK 资源边界

`EdgeFleetCoreStack`（W10 已部署）管理：

- SQS 入站队列 `edgefleet-ingest`（Standard）与 DLQ `edgefleet-ingest-dlq`、Redrive Policy（maxReceiveCount=5）。
- IoT Rules（telemetry / events / config ACK / lifecycle connected / lifecycle disconnected）与其专用 IAM Role `edgefleet-iot-rule-role`。
- 设备模板策略（共享 IoT Policy `edgefleet-device-template`，基于 Thing Policy Variables）。
- CloudWatch Log Group `/edgefleet/v1/app`（保留期 7 天）。

`EdgeFleetLightsailStack`（W10 仅 synth，不部署；W11 应用部署时再 deploy，验收后 destroy）管理：

- Lightsail Instance（2GB 套餐 `small_3_0`、Ubuntu 24.04）、Static IP 及实例防火墙（80/22 仅放行 `adminCidr` 上下文配置）。

设备 Thing、设备证书与每设备私钥仍通过 Provisioning 程序创建，不进入 IaC/CloudFormation；Provisioning 只把新证书 attach 到 CDK 管理的模板策略。

### 13.2 CDK 目录

```text
infra/
  bin/edgefleet.ts        # 入口：注册 CoreStack 与 LightsailStack
  lib/core-stack.ts       # SQS/DLQ、IoT Rules、模板策略、规则角色、日志组
  lib/lightsail-stack.ts  # Lightsail 实例、静态 IP、防火墙（延后部署）
  cdk.json                # context: account / region / adminCidr
```

CDK 状态由 CloudFormation Stack 管理，无需本地 state 文件；`cdk.out/` 不提交版本库。首次部署前执行一次 `npx cdk bootstrap aws://<account>/ap-northeast-1`。

### 13.3 GitHub Actions

CI：

1. Go fmt / vet / test。
2. 前端 lint / typecheck / build。
3. Docker Buildx 构建 API、Worker、Web 镜像。
4. 镜像推送 GHCR，使用 commit SHA 作为不可变标签。

CD：

1. SSH 连接 Lightsail。
2. 拉取目标 SHA 镜像。
3. 更新 Compose 镜像标签。
4. 执行 `docker compose up -d`。
5. 调用健康检查接口（`http://<static-ip>/health`）。
6. 失败时保留旧镜像标签，支持人工回滚。

GitHub Actions 第三方 Action 应固定到审核过的 commit SHA 或受控版本；部署密钥只存 GitHub Secrets，不写入仓库。

---

## 14. 资源成本与预算控制

### 14.1 基础资源

| 资源 | 方案 | 费用控制方式 |
|---|---|---|
| Lightsail | 2GB Linux 套餐 | 仅 W11 应用部署阶段存在；W12 验收后删除实例和静态 IP（不保留快照） |
| PostgreSQL | Docker 容器 | 不购买 RDS |
| AWS IoT Core | 3～5 台低频模拟设备 | 限制连接数、消息频率和 Shadow 更新次数 |
| SQS | Standard Queue + DLQ | 控制消息量和保留期 |
| CloudWatch | 短期日志保留 | 设置 3～7 天保留期 |
| S3 | 可选少量诊断文件 | 默认私有，生命周期清理 |
| 域名/HTTPS | 不使用 | Web 通过 Lightsail 静态 IP + HTTP 访问，无域名与证书费用 |
| NAT Gateway | 不创建 | 避免固定小时费用 |
| ECS/RDS/Timestream | 不使用 | 超出 MVP 需要 |

### 14.2 模拟负载估算

默认 3 台设备，每台 60 秒一条 telemetry：

```text
3 devices × 60 messages/hour × 24 hours × 30 days
= 129,600 telemetry messages/month
```

5 台设备时约为 216,000 条/月。此估算只计算 telemetry，不包括 config ACK、Lifecycle Events、Shadow 请求和规则动作。实际 IoT Core 账单还按连接、消息、Shadow/Registry 操作、规则触发和动作等维度分别计费。

### 14.3 费用安全措施

- 创建 AWS Budget 并启用邮件告警。
- 每周查看 Billing 和 Cost Explorer。
- 模拟器默认 3 台设备，必要时才扩至 5 台。
- 不做持续高频压测。
- 关闭不需要的规则、实例和日志。
- 完成三个月项目后销毁不再使用的 AWS 资源。
- 账号注册已超过免费额度期，预算不依赖任何免费额度。
- Lightsail 仅在 W11 应用部署阶段创建，W12 验收后立即销毁实例与静态 IP（未绑定的静态 IP 与快照也会计费，不保留快照）。

---

## 15. 测试策略

### 15.1 单元测试

- 遥测 Payload 校验。
- Shadow Desired 配置校验。
- 配置 revision 处理。
- 配置任务超时与取代逻辑。
- 设备事件状态机。
- SQS 消息幂等处理。

### 15.2 集成测试

- PostgreSQL Migration 和 Repository。
- AWS IoT Shadow API（使用开发 AWS 账户）。
- SQS 消息入队与消费。
- IoT Rule 到 SQS 的实际路由。
- MQTT X.509 接入和 Topic 权限。

### 15.3 端到端测试

1. Provisioning 创建设备。
2. Simulator 连接 IoT Core。
3. 发布遥测并在 Web 查询。
4. Web 更新 Desired。
5. Simulator 应用 Delta 并上报 Reported。
6. 断开设备、更新 Desired、重连并同步。
7. 使用设备 A 访问设备 B Topic，验证被拒绝。
8. 注入重复消息，验证只入库一次。
9. 注入无效配置，验证任务失败并保留原因。

---

## 16. 风险与技术决策记录

| 编号 | 决策/风险 | 处理方式 |
|---|---|---|
| ADR-001 | 不购买真实硬件 | 用 Go Simulator 验证真实 AWS 云端链路 |
| ADR-002 | 模块化单体 | 12 周周期和低规格服务器下减少运维复杂度 |
| ADR-003 | Shadow 只保存配置状态 | 高频遥测写入 PostgreSQL |
| ADR-004 | 遥测经 SQS | API 与设备流量解耦，消费者实现幂等 |
| ADR-005 | 使用 SQS Standard | 接受重复和乱序，不依赖顺序语义 |
| ADR-006 | 不使用 RDS/ECS | 控制三个月预算 |
| ADR-007 | 设备私钥由本地脚本生成 | 避免 Web/API/State 泄露私钥 |
| ADR-008 | 每设备一个未完成配置任务 | 简化 Shadow 写入竞争与任务归属 |

仓库 `docs/adr/` 记录本次访谈新增的决策（独立编号）；本表保留为历史基线。

---

## 17. 开发目录建议

```text
iot-aws/
├── backend/
│   ├── cmd/api/
│   ├── cmd/worker/
│   ├── cmd/provision/
│   ├── internal/modules/
│   ├── internal/platform/aws/iot/
│   ├── internal/platform/aws/sqs/
│   ├── internal/platform/database/
│   ├── migrations/
│   └── Dockerfile
├── frontend/
│   ├── app/
│   ├── components/
│   ├── services/
│   └── Dockerfile
├── simulator/
│   ├── cmd/simulator/
│   ├── internal/mqtt/
│   ├── internal/shadow/
│   ├── internal/telemetry/
│   └── internal/device/
├── infra/
│   ├── bin/
│   └── lib/
├── deployments/
│   ├── docker/
│   └── scripts/
├── docs/
│   ├── PRD.md
│   ├── TECHNICAL-ARCHITECTURE.md
│   └── adr/
├── .github/workflows/
├── CONTEXT.md
├── docker-compose.yml
├── Makefile
└── README.md
```

---

## 18. 官方参考资料

以下官方文档作为实现依据；AWS 服务行为、配额和价格在实施前应再次核对。

1. [AWS IoT Core Developer Guide](https://docs.aws.amazon.com/iot/latest/developerguide/what-is-aws-iot.html)
2. [AWS IoT Device Shadow Service](https://docs.aws.amazon.com/iot/latest/developerguide/iot-device-shadows.html)
3. [Interacting with Device Shadows](https://docs.aws.amazon.com/iot/latest/developerguide/device-shadow-data-flow.html)
4. [Device Shadow MQTT Topics](https://docs.aws.amazon.com/iot/latest/developerguide/device-shadow-mqtt.html)
5. [AWS IoT MQTT Topics](https://docs.aws.amazon.com/iot/latest/developerguide/topics.html)
6. [AWS IoT Security Best Practices](https://docs.aws.amazon.com/iot/latest/developerguide/security-best-practices.html)
7. [X.509 Client Certificates](https://docs.aws.amazon.com/iot/latest/developerguide/x509-client-certs.html)
8. [AWS IoT Rules](https://docs.aws.amazon.com/iot/latest/developerguide/iot-rules.html)
9. [AWS IoT SQL Reference](https://docs.aws.amazon.com/iot/latest/developerguide/iot-sql-reference.html)
10. [AWS IoT SQS Rule Action](https://docs.aws.amazon.com/iot/latest/developerguide/sqs-rule-action.html)
11. [AWS IoT Core Pricing](https://aws.amazon.com/iot-core/pricing/)
12. [Amazon Lightsail Pricing](https://aws.amazon.com/lightsail/pricing/)

