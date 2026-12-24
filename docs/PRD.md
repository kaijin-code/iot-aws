# EdgeFleet IoT — 产品需求文档（PRD）

| 项目 | 内容 |
|---|---|
| 产品名称 | EdgeFleet IoT |
| 文档版本 | V1.0 |
| 文档状态 | MVP 基线 / 待开发 |
| 产品类型 | 工业设备远程监控与配置平台 |
| 目标区域 | AWS Tokyo（`ap-northeast-1`） |
| 核心技术 | AWS IoT Core、Device Shadow、MQTT、X.509 |
| 应用技术栈 | Go + Gin、Next.js + TypeScript、PostgreSQL |
| 设备接入 | Go Device Simulator，不采购硬件 |
| 计划周期 | 12 周 |
| 项目预算约束 | 三个月总支出目标不超过 50 美元（约人民币 360 元），实际以 AWS 账单为准 |

---

## 1. 产品概述

### 1.1 产品背景

中小型工厂的设备可能分布在不同车间或地点，运维人员需要集中了解设备连接状态、运行指标和配置状态。传统依赖人工巡检或本地独立监控的方式，容易出现状态分散、设备离线不易发现、参数调整需要到场、配置执行结果无法追踪等问题。

EdgeFleet IoT 提供一个轻量级工业设备云端管理平台：设备通过 MQTT 安全连接 AWS IoT Core，周期性上报遥测数据；平台通过 Device Shadow 管理设备期望配置与设备实际配置；运维人员通过 Web 控制台查看设备、修改配置和跟踪执行结果。

V1.0 使用 Go 程序模拟设备，不依赖实体传感器、ESP32 或 PLC。模拟器必须真实连接 AWS IoT Core，而不是只在本地伪造 MQTT 消息，以便验证设备身份、证书授权、MQTT 通信和 Shadow 同步链路。

### 1.2 产品定位

面向中小型工业企业的轻量级设备接入、运行监控和远程参数管理平台。首版聚焦设备生命周期、低频遥测、远程配置和设备离线恢复，不定位为完整工业互联网平台、SCADA 或 MES。

### 1.3 产品目标

1. 建立设备台账，管理设备与 AWS IoT Thing 的映射关系。
2. 使用每设备独立 X.509 证书完成 MQTT/TLS 设备接入。
3. 采集并查询温度、湿度、振动、电压等模拟遥测数据。
4. 使用 AWS IoT Device Shadow 实现 Desired、Reported、Delta 配置同步。
5. 支持设备离线期间更新期望配置，并在设备重连后应用最新配置。
6. 使用 IoT Rules、SQS 和 Go Worker 处理异步遥测与设备事件。
7. 提供设备在线状态、历史趋势、配置任务和远程配置的 Web 界面。
8. 使用 AWS CDK 和 GitHub Actions 建立可重复的云资源管理与交付流程。

### 1.4 成功标准

V1.0 达到以下结果即视为 MVP 完成：

- 至少 3 台 Go 模拟设备使用独立证书接入 AWS IoT Core。
- 设备能按设定周期上报遥测数据，数据经过 IoT Rules 和 SQS 后写入 PostgreSQL。
- Web 用户能修改设备配置，完整演示 Desired → Delta → 设备应用 → Reported。
- 设备离线期间修改配置，重连后能获取并应用最新 Desired 状态。
- 重复投递的消息不会造成重复入库。
- 设备证书权限被限制在本设备身份和必要 Topic 范围内。
- 应用能通过 Docker Compose 部署，AWS CDK 管理主要 AWS 资源，GitHub Actions 能完成构建和部署。

---

## 2. 用户与使用场景

### 2.1 用户角色

| 角色 | 主要职责 | 典型权限 |
|---|---|---|
| 平台管理员 | 管理组织、用户、设备、接入配置 | 全部管理权限 |
| 设备运维人员 | 监控设备、修改设备配置 | 查看设备、创建配置任务 |
| 只读观察者 | 查看设备状态和历史数据 | 只读访问设备和数据 |

V1.0 仅初始化一个演示组织，但数据模型保留 `organization_id`，不得将客户端传入的组织 ID 当作可信权限依据。组织上下文必须由后端认证信息确定。

### 2.2 核心场景

**场景 A：设备接入**

1. 管理员运行设备 Provisioning 脚本创建 Thing、证书和设备策略。
2. 脚本将设备证书、私钥和 CA 文件保存到模拟器本地安全目录。
3. 管理员在 Web 平台登记设备信息并关联 Thing Name。
4. 启动模拟器，设备通过 MQTT/TLS 建立连接。
5. 平台显示设备已连接，并记录首次连接时间。

**场景 B：设备遥测监控**

1. 模拟设备每 60 秒生成一条遥测数据。
2. 设备向本设备的 telemetry Topic 发布 JSON 消息。
3. AWS IoT Rule 将消息转发至 SQS Standard Queue。
4. Go Worker 校验消息、去重并写入 PostgreSQL。
5. Web 设备详情页展示最新值和历史趋势。

**场景 C：远程修改配置**

1. 运维人员在设备详情页修改采样间隔或报警阈值。
2. Go API 校验参数和用户权限，创建配置任务。
3. Outbox Publisher 调用 AWS IoT Data Plane 的 `UpdateThingShadow` 更新 Named Shadow `config` 的 Desired 状态。
4. AWS IoT Core 计算 Delta 并通过 Shadow MQTT Topic 通知设备。
5. 模拟器校验并应用配置，更新 Shadow Reported。
6. 设备发布配置 ACK，IoT Rule 转发到 SQS。
7. Worker 更新配置任务状态，Web 显示应用结果。

**场景 D：设备离线恢复**

1. 模拟器主动断开 MQTT 连接。
2. 管理员在 Web 平台修改设备期望配置。
3. 云端 Shadow 保存最新 Desired，配置任务等待设备应用。
4. 模拟器重连，先订阅 Shadow 响应与 Delta Topic，再请求当前 Shadow。
5. 模拟器应用最新配置并更新 Reported。
6. 平台显示最新配置已同步。

---

## 3. 产品范围

### 3.1 V1.0 功能范围

| 模块 | 功能 | 优先级 |
|---|---|---|
| 用户与权限 | 登录、退出、种子用户与角色、API 权限 | P0 |
| 组织 | 演示组织（单组织，数据模型保留 `organization_id`） | P0 |
| 设备管理 | 设备新增、编辑、停用、详情 | P0 |
| 设备接入 | Thing 映射、证书元数据、接入状态 | P0 |
| 设备模拟器 | MQTT/TLS、遥测、重连、Shadow 处理 | P0 |
| 遥测接入 | Topic、IoT Rules、单队列 SQS + DLQ、Worker、去重、设备事件入库 | P0 |
| 设备监控 | 设备在线状态、最新数据、历史趋势 | P0 |
| Device Shadow | Named Shadow、Desired、Reported、Delta | P0 |
| 远程配置 | 配置校验、配置任务、ACK、超时与取代状态 | P0 |
| 运维交付 | AWS CDK、Docker Compose、CI/CD（含自动部署）、日志 | P0 |

### 3.2 明确不包含

V1.0 不实现以下功能：

- 真实 PLC、Modbus RTU/TCP、OPC UA 或 CAN 总线接入。
- 固件 OTA、设备批量固件升级。
- AWS IoT Fleet Provisioning 自动量产注册流程。
- AWS IoT Device Defender、IoT SiteWise、Timestream 等额外服务的生产级集成。
- 多组织 SaaS 注册、订阅计费和完整租户控制台。
- 复杂告警规则编排、短信/电话通知。
- 设备自动控制、安全联锁或具有物理危险的执行器控制。
- 跨 Region 高可用和灾备。
- 大规模设备压测或生产 SLA 承诺。
- 基础告警、操作审计、设备分组、站点/区域管理与系统设置页面（V1.0 裁剪项，见 ADR-0002）。

这些功能可以列入后续版本，不得挤占三个月核心里程碑。

---

## 4. 功能需求与验收标准

### FR-01 用户认证与权限

**需求**
- 用户可以登录和退出。
- 用户拥有管理员、运维人员、只读观察者角色。
- 后端对每个管理 API 执行权限检查。
- 前端隐藏无权限操作只是体验优化，不能代替后端授权。

**验收**
- 未认证请求不能访问受保护 API。
- 只读角色不能修改设备配置或证书状态。
- 密码以强哈希形式保存，不存储明文。
- Web 会话凭证不得放在 `localStorage` 中；会话 Cookie 配置 HttpOnly 与 SameSite。V1.0 通过 Lightsail 静态公网 IP + HTTP 访问（不启用 Secure，HTTP 下无法生效），并以 Lightsail 防火墙仅放行管理员固定公网 IP 缓解明文传输风险。

### FR-02 设备管理

**需求**
- 创建、查看、编辑、停用设备。
- 设备包含设备编码、名称、类型、厂商、型号、固件版本、Thing Name。
- 设备列表支持按编码、名称、类型、在线状态筛选。
- 设备详情展示连接状态、最近遥测时间、最新指标和配置状态。

**验收**
- 业务设备编码在组织内唯一。
- Thing Name 全局唯一并与 AWS IoT Thing 一致。
- 停用设备不能创建新的配置任务。
- 设备停用不删除历史遥测和配置任务记录。

### FR-03 设备 Provisioning

**需求**
- 使用管理员本地 Go 程序（AWS SDK for Go v2，无需 aws CLI）创建 AWS IoT Thing、X.509 证书，并把证书关联到共享设备模板策略（IoT Policy，使用 Thing Policy Variables）。
- 每台模拟设备使用独立证书和独立 MQTT Client ID。
- 私钥只在 Provisioning 时生成并保存到模拟器本地安全目录。
- Web 平台只保存证书 ID、ARN、状态和关联设备，不读取或存储私钥。

**验收**
- 每个模拟设备有独立证书。
- 私钥文件权限受限，不进入 Git、Docker 镜像、IaC/CloudFormation 参数或数据库。
- 撤销/停用证书后，该设备不能继续建立有效连接。
- 设备策略不能访问其他设备的 Topic 或 Shadow。

### FR-04 设备模拟器

**需求**
- 支持 3～5 台模拟设备并发运行。
- 支持 MQTT over TLS、自动重连和随机退避。
- 每台设备生成温度、湿度、振动、电压指标。
- 每条消息具有 `eventId`、`bootId`、`sequence` 和 `deviceTime`。
- 支持命令行启动、停止、断连和恢复。

**默认参数**
- 设备数：3 台起，最多 5 台作为默认演示范围。
- 遥测周期：60 秒。
- MQTT QoS：1。
- 消息大小：控制在 5 KB 以内。

**验收**
- 每台设备独立连接并持续上报。
- 模拟器断线后自动重连。
- `sequence` 在同一 `bootId` 内递增。
- 重启后生成新的 `bootId`。

### FR-05 MQTT 遥测接入

**需求**
- 设备通过约定 Topic 发布 telemetry、events、config ACK。
- IoT Rules 对消息进行基础筛选和转发。
- SQS 使用单一 Standard Queue（`edgefleet-ingest`）加 DLQ；各 IoT Rule 向消息注入 `messageType` 字段，由 Worker 分发。
- Worker 校验 schema、设备身份、消息 ID 和时间字段。
- 按 `eventId` 去重并写入 PostgreSQL。
- 设备自报的 events 消息写入 `device_events` 表；Lifecycle Events 只更新设备在线状态，不写入 `device_events`。

**验收**
- 有效遥测数据能够入库并查询。
- 无效 JSON 或不合法字段不会污染业务表，并生成可排查日志。
- 重复投递不会重复写入。
- 消息乱序不会回退设备的最新状态。

### FR-06 Device Shadow

**需求**
- 每台设备使用 Named Shadow `config`。
- Web 用户可以查询 Desired 与 Reported。
- Go API 能更新 Desired。
- 设备订阅 Delta 并应用配置。
- 设备上报 Reported。
- 系统保存 Shadow Version、业务 revision 和关键快照。

**验收**
- 完整完成 Desired → Delta → Apply → Reported。
- 设备离线时更新 Desired，设备重连后应用最新配置。
- 能处理 Shadow 版本冲突并进行有限次数重试。
- 能处理设备拒绝参数、应用失败和 ACK 超时。
- 设备不会把尚未实际应用的 Desired 直接复制到 Reported。

### FR-07 远程配置任务

**需求**
- 配置参数：采样间隔、温度阈值、振动阈值、运行模式。
- Go API 校验范围和用户权限。
- 每次变更创建 `config_jobs` 记录，记录请求人、配置 revision、Desired 内容和结果。
- 每台设备 V1.0 同时只允许一个未完成的配置任务，避免配置提交竞态；同一设备再次提交新配置时，旧任务自动置为 `CANCELLED`（被新任务取代），新任务以递增 revision 覆盖 Desired。

**状态**
- `PENDING`：任务已创建，等待 outbox 发布者提交 Shadow。
- `SUBMITTING`：正在向 Shadow 写入 Desired。
- `SENT`：Desired 已写入 Shadow，等待设备应用与 ACK。
- `APPLIED`：设备 ACK 匹配且成功应用配置。
- `FAILED`：设备拒绝参数或应用失败。
- `TIMED_OUT`：设备在线且进入 `SENT` 后 120 秒内未收到匹配 ACK。
- `CANCELLED`：被同一设备上新的配置任务取代；不提供手动取消接口。

**超时与取代规则**
- 设备离线期间提交的任务不因时间进入 `TIMED_OUT`，保持 `SENT` 等待设备重连应用（离线恢复场景）。
- 设备在线且进入 `SENT` 后 120 秒内未收到匹配 ACK，任务标记 `TIMED_OUT`。
- 过期或不匹配的 ACK 只更新 Shadow 快照，不得推进当前任务状态。

**验收**
- 配置提交有唯一任务 ID。
- Shadow 更新成功后记录对应版本。
- 只有设备应用后上报匹配 revision，任务才能标记 `APPLIED`。
- 过期或不匹配的 ACK 不得完成当前任务。

### FR-08 设备连接状态

**需求**
- 处理 AWS IoT Core Lifecycle Events。
- Lifecycle Events 只用于更新在线状态，不写入设备事件表。
- 结合设备心跳和最后遥测时间作为辅助判断。
- 在线状态：`ONLINE`、`OFFLINE`、`UNKNOWN`。
- 记录最后连接和最后数据时间。

**默认规则**
- 设备任意一条有效上行消息（telemetry、events、config ACK）即视为一次心跳，不设独立心跳消息与 Topic。
- 连续 180 秒（3 个遥测周期）无有效心跳，可标记业务状态为离线。
- Lifecycle Events 与心跳结果冲突时，按事件时间、连接版本和服务端接收时间进行防乱序处理。

**验收**
- 能显示设备连接、断开和最近在线时间。
- 重复或乱序 Lifecycle Event 不应随意覆盖较新的连接状态。

### FR-09 历史数据与监控

**需求**
- 设备详情展示最近遥测值。
- 支持按时间范围查询遥测历史。
- 设备总数、在线数、离线数可统计。
- 展示温度、湿度、振动和电压趋势图。

**验收**
- 查询按设备和时间范围过滤。
- 列表分页，避免一次加载全部遥测。
- 明确区分设备采集时间 `occurred_at` 和云端接收时间 `received_at`。

### FR-10 基础告警（V1.0 裁剪，不实现）

V1.0 不实现基础告警，保留在后续版本规划中（见 ADR-0002）。

### FR-11 运维与自动化

**需求**
- Docker Compose 启动 API、Worker、Web、PostgreSQL 和反向代理。
- AWS CDK 管理 Lightsail 和所需 AWS 服务资源。
- GitHub Actions 完成测试、镜像构建、推送和部署。
- 应用日志可在主机查看，重要日志按预算接入 CloudWatch。

**验收**
- 新环境可根据文档重新创建资源。
- 代码合并到 `main` 后可触发自动化部署。
- 部署完成执行健康检查。
- 失败时保留上一版本镜像用于人工回滚。

---

## 5. 页面与信息架构

| 页面 | 主要内容 |
|---|---|
| 登录页 | 用户登录、错误提示 |
| 设备列表 | 设备编码、名称、类型、在线状态、最后在线时间 |
| 设备详情 | 基础信息、实时指标、历史趋势、Shadow 状态 |
| 远程配置 | Desired 配置编辑、提交、执行状态、错误信息 |
| 配置任务 | 配置任务列表、revision、状态、请求人、时间 |

V1.0 页面范围裁剪为以上 5 个；仪表盘、设备事件、告警中心、设备分组、系统设置页面不在 V1.0 范围（见 ADR-0002）。

Web 端实时性采用初版轮询（例如每 5～10 秒刷新设备摘要，历史趋势按需查询），不把 WebSocket/SSE 实时推送作为 P0 必需能力。后续可根据需要再升级。

---

## 6. 非功能需求

### 6.1 安全

- 所有设备使用独立 X.509 身份。
- MQTT 使用 TLS，设备验证 AWS 服务端证书。
- 设备模板策略按设备限制 Client ID、Topic 和 Shadow 权限。
- 后端 AWS 权限采用最小权限。
- 私钥不进入 Git、镜像、数据库、IaC/CloudFormation 参数和日志。
- Web 管理接口执行用户身份与角色权限校验。
- V1.0 Web 控制台通过公网 IP + HTTP 提供，Lightsail 防火墙仅放行管理员固定公网 IP；HTTPS 推迟到后续版本。
- 配置修改留存于配置任务记录（请求人、时间、内容与结果）。
- 默认不公开设备 Topic 和 S3 对象。

### 6.2 可靠性

- MQTT QoS 1 允许重复投递，业务必须幂等。
- SQS Standard Queue 不保证消息顺序，业务必须容忍重复和乱序。
- Worker 只有持久化处理成功后才删除消息。
- 对暂时性错误进行有限重试，超限进入 DLQ。
- Shadow 更新采用版本控制和有限重试。
- 设备断线后自动重连并重新同步 Shadow。

### 6.3 性能与规模

V1.0 目标规模：3～5 台模拟设备、60 秒一次遥测、消息体小于 5 KB。此规模用于功能验证，不代表生产容量承诺。

### 6.4 可维护性

- API 和 Worker 分进程运行，但共享业务模块。
- 数据库结构通过 Migration 管理。
- 重要接口、Topic、Shadow Schema 版本化。
- 核心流程提供单元测试和集成测试。
- 项目文档可以支持开发者从零部署。

### 6.5 成本

- 目标周期为 3 个月，总预算不超过 50 美元（约人民币 360 元）。
- 优先采用 Lightsail 2GB、Docker PostgreSQL、SQS Standard Queue 和少量 IoT Core 请求。
- 不购买 RDS、ECS、NAT Gateway、Timestream 或 IoT SiteWise。
- 模拟设备默认 3 台，每台 60 秒一条遥测；压测前先测算成本。
- Lightsail 2GB（`small_3_0`，约 $12/月，按小时折算至封顶）只在 W11 应用部署阶段创建；W12 验收后立即 `cdk destroy EdgeFleetLightsailStack`（同时释放静态 IP、不保留快照），避免未绑定静态 IP 与快照继续计费。
- 不购买域名，Web 控制台通过 Lightsail 静态公网 IP + HTTP 访问，无域名与证书费用。
- 设置 AWS Budget 告警并每周检查 Cost Explorer/Billing。
- AWS IoT Core 的连接、消息、Shadow/Registry、规则触发和动作分别计费；账号已无免费额度，预算不依赖免费额度。

---

## 7. 12 周开发计划

| 周次 | 主要任务 | 交付物 | 验收重点 |
|---|---|---|---|
| W1 | 仓库初始化、架构骨架、Migration、登录、CI 基础 | 可运行的 API/Web 基础项目 | 本地启动与健康检查 |
| W2 | 设备 CRUD（含演示组织种子数据） | 设备管理页面和 API | 设备可登记并关联 Thing Name |
| W3 | Go Provisioning 程序、X.509、设备模板策略 | 设备证书和 Thing 创建流程 | 独立身份、最小权限 |
| W4 | Go Simulator、MQTT/TLS、Telemetry Topic | 设备连接和遥测上报 | 3 台模拟设备连接成功 |
| W5 | IoT Rules、单队列 SQS/DLQ、Go Worker、events 入库 | 遥测消息处理链路 | 消息可入库、重复可去重 |
| W6 | Named Shadow、Desired/Reported/Delta、Outbox Publisher | Shadow 同步 Demo | 远程修改配置成功 |
| W7 | Config Job、ACK、超时与取代状态 | 配置任务管理 | 成功/失败/超时/取代状态可追踪 |
| W8 | Lifecycle Event、在线状态（180 秒兜底）、历史趋势 | 设备监控页面 | 在线、离线和历史查询 |
| W9 | 单元测试、集成测试、可靠性测试（重复、乱序、越权） | 测试覆盖核心链路 | 幂等与权限边界可验证 |
| W10 | AWS CDK（CoreStack：SQS/IoT Rules/模板策略/IAM/日志；LightsailStack 仅 synth） | IaC 部署 | 可合成、可创建、可销毁 |
| W11 | GitHub Actions CI/CD（含自动部署）、镜像部署、IP + HTTP 访问、日志 | CI/CD 流水线 | 自动构建、部署、健康检查 |
| W12 | 端到端测试、文档（部署/排查/费用/销毁） | V1.0 Release | 四个核心演示场景通过 |

### 开发优先级规则

如果进度落后，按以下顺序保留交付：

1. 设备 MQTT 接入和 X.509 权限。
2. Device Shadow Desired → Delta → Reported。
3. 遥测数据经 SQS 入库和查询。
4. 设备离线恢复。
5. AWS CDK 和 GitHub Actions。
6. 界面美化、复杂告警和额外分析功能（非 V1.0 范围）。

---

## 8. MVP 端到端验收清单

- [ ] 管理员可以登录并创建设备台账。
- [ ] 每台设备有独立 Thing 与 X.509 证书，并关联共享设备模板策略。
- [ ] 设备私钥只保存在模拟器本地安全目录。
- [ ] 至少 3 台 Go 模拟设备同时连接 AWS IoT Core。
- [ ] 设备持续发布 telemetry 消息。
- [ ] IoT Rule 将 telemetry 消息送入 SQS Standard Queue。
- [ ] Worker 完成校验、去重和 PostgreSQL 入库。
- [ ] Web 展示设备最新遥测值和历史趋势。
- [ ] Web 修改 Desired，设备收到 Delta 并应用。
- [ ] 设备上报 Reported，平台确认配置任务结果。
- [ ] 设备离线期间修改配置，重连后同步最新配置。
- [ ] 设备证书无法访问其他设备 Topic/Shadow。
- [ ] 设备离线与配置失败可以被识别并记录为状态。
- [ ] AWS CDK 可管理主要 AWS 资源。
- [ ] GitHub Actions 可构建和部署应用。
- [ ] 文档记录部署、故障排查、费用检查和资源销毁步骤。

---

## 9. 风险与应对

| 风险 | 影响 | 应对方式 |
|---|---|---|
| 证书私钥泄露 | 设备身份被冒用 | 每设备独立证书、脚本本地保存、严禁入库/入 Git |
| MQTT QoS 1 重复消息 | 遥测重复入库 | eventId 唯一约束、幂等消费 |
| SQS 消息乱序 | 最新设备状态回退 | sequence/bootId、时间戳及连接事件版本检查 |
| Shadow 版本冲突 | 配置覆盖或更新失败 | Get 最新版本、合并后有限重试 |
| 设备配置应用失败 | 云端与设备状态不一致 | Reported 只记录实际状态，配置任务记录失败 |
| 设备离线 | 配置不能立即执行 | Desired 保留最新状态，重连后重新同步 |
| 2GB 内存不足 | 服务不稳定 | 模拟器本地运行、限制容器内存、减少后台组件 |
| AWS 费用超预算 | 成本风险 | 低频模拟、预算告警、定期销毁非必要资源 |
| 开发范围膨胀 | 12 周无法交付 | 严格执行 P0/P1/P2，排除 OTA 和真实工业协议 |

---

## 10. 版本规划

### V1.0

完成设备接入、MQTT 遥测、Named Shadow、远程配置、SQS 异步处理、设备监控和云端部署。

### V1.1

增加更完整的告警规则、批量设备管理、证书轮换工具、数据导出和设备分组分析。

### V2.0

评估真实 ESP32/工业网关接入、Modbus 网关、AWS IoT Jobs、Fleet Provisioning、Device Defender 或 IoT SiteWise。

---

## 11. 参考资料

- [AWS IoT Core Developer Guide](https://docs.aws.amazon.com/iot/latest/developerguide/what-is-aws-iot.html)
- [AWS IoT Device Shadow](https://docs.aws.amazon.com/iot/latest/developerguide/iot-device-shadows.html)
- [AWS IoT Security Best Practices](https://docs.aws.amazon.com/iot/latest/developerguide/security-best-practices.html)
- [AWS IoT Core Pricing](https://aws.amazon.com/iot-core/pricing/)
- [Amazon Lightsail Pricing](https://aws.amazon.com/lightsail/pricing/)

