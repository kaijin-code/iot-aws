# EdgeFleet IoT

工业设备远程监控与配置平台的领域术语表。本项目以该产品的 V1.0 MVP 为载体，用于个人学习 AWS IoT 链路。

## 语言

**设备 (Device)**：
EdgeFleet 台账中受管的一台工业设备，组织内以设备编码唯一标识，与一个 AWS IoT Thing 一一对应。
_避免使用_：终端、节点、IoT 设备

**Thing**：
AWS IoT 中代表一台设备身份的注册对象；Thing Name 全局唯一，并作为该设备的 MQTT Client ID。
_避免使用_：设备对象、影子设备

**设备模板策略 (Device Template Policy)**：
所有设备共用的一份 IoT Policy，把连接与 Topic/Shadow 权限限定在每台设备自身（连接时客户端 ID 必须等于 Thing Name）。
_避免使用_：每设备策略、独立 Policy

**心跳 (Heartbeat)**：
设备任意一条有效上行消息即视为一次心跳；不存在单独的心跳消息类型。
_避免使用_：heartbeat 消息、独立心跳 Topic

**在线状态 (Connection Status)**：
设备与 AWS IoT Core 当前的 MQTT 连接状态，取值 `ONLINE`、`OFFLINE`、`UNKNOWN`；以 Lifecycle Events 为主事实源，心跳仅作兜底观测。
_避免使用_：设备状态、连接与否

**UNKNOWN（在线状态）**：
从未收到过该设备的 Lifecycle Event 或任何上行消息时的在线状态。
_避免使用_：未知、未连接

**运行状态 (Operating State)**：
设备上报的业务运行状态（如 `running`），与在线状态无关，不代表 MQTT 连接情况。
_避免使用_：状态（单独使用时与在线状态混淆）

**配置任务 (Config Job)**：
对一台设备发起的一次远程配置变更记录，每次变更对应一个新的配置 revision。
_避免使用_：配置作业、配置单、变更任务

**配置 revision**：
EdgeFleet 为每台设备维护的配置版本号，随每次配置变更递增，用于识别变更与匹配 ACK；与 AWS IoT Shadow 服务维护的 `version` 不是同一个东西。
_避免使用_：配置版本（单独使用时与 Shadow version 混淆）

**配置 ACK (Config ACK)**：
设备真实应用配置后通过 config/ack Topic 上报的结果消息，携带配置 revision、Shadow version 与应用结果（成功或失败及错误码）。
_避免使用_：配置回执、ACK 消息（单独使用时泛指 MQTT 确认）

**未完成配置任务**：
仍处于 PENDING、SUBMITTING 或 SENT 的配置任务；同一设备同一时刻最多一个。
_避免使用_：进行中的任务、活跃任务

**TIMED_OUT（配置任务）**：
配置任务终态：设备在线且期望配置已写入 Shadow 后，未在规定时间内收到匹配 ACK。设备离线期间提交的任务不会因时间进入此状态。
_避免使用_：超时失败、过期

**CANCELLED（配置任务）**：
配置任务终态：同一设备提交了更新的配置任务而被取代。不存在手动取消。
_避免使用_：已取消、手动取消

**设备事件 (Device Event)**：
设备通过 events Topic 主动上报的异常或状态消息，带全局唯一 eventId。
_避免使用_：事件（单独使用时会与 Lifecycle Event 混淆）

**Lifecycle Event**：
AWS IoT Core 发布的设备连接/断开事件，是判断在线状态的主事实源；不属于设备事件，不写入设备事件表，也没有 eventId。
_避免使用_：连接事件（与设备自报事件混淆）
