# V1.0 范围裁剪为核心 IoT 链路与五个页面

项目定位为个人学习 AWS IoT（见 ADR-0001），单人按每周不超过 15 小时推进，因此 V1.0 只保留登录、设备列表、设备详情、远程配置、配置任务五个页面与核心云链路（Provisioning、Simulator、Rules/SQS/Worker、Shadow、在线状态），砍掉告警、审计、设备分组、站点/区域、系统设置页和演示视频。Terraform 保留以学习 IaC，GitHub Actions 自动部署由用户明确要求保留。
