# IaC 改用 AWS CDK v2（TypeScript），Lightsail 推迟到 W11 再创建

原计划用 Terraform 管理 AWS 资源并在 W10 创建 Lightsail；考虑到本机已有 Node 20 且不引入额外 IaC 运行时或本地 state 文件，W10 改用 AWS CDK v2（TypeScript，`infra/`），状态由 CloudFormation 管理（已执行 `cdk bootstrap` 创建 CDKToolkit stack）。资源拆为 `EdgeFleetCoreStack`（SQS 进站队列 + DLQ、规则 IAM 角色、5 条 IoT Rules、设备模板策略、CloudWatch Log Group，W10 已部署）与 `EdgeFleetLightsailStack`（Lightsail 2GB 实例 + 静态 IP + 防火墙；W10 仅 synth 不部署，推迟到 W11 应用部署时再 deploy、验收后 destroy），以把计费开始时间推迟到实际需要时。原 Terraform 方案与本地 state 约定作废；后续如需更换 IaC 方式需重新评审。
