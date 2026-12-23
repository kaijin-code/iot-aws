"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { Alert, Button, Card, Descriptions, Space, Spin, Tag, Typography } from "antd";
import { ApiError, Device, deviceApi } from "@/services/api";

function formatTime(value: string) {
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

const connectionLabels: Record<string, string> = {
  ONLINE: "在线",
  OFFLINE: "离线",
  UNKNOWN: "未知",
};

export default function DeviceDetailPage() {
  const params = useParams<{ id: string }>();
  const [device, setDevice] = useState<Device | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    deviceApi
      .get(params.id)
      .then((res) => {
        if (!cancelled) setDevice(res.device);
      })
      .catch((err) => {
        if (cancelled) return;
        setError(err instanceof ApiError ? err.message : "加载设备详情失败");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [params.id]);

  if (loading) {
    return (
      <div style={{ padding: 48, textAlign: "center" }}>
        <Spin />
      </div>
    );
  }

  if (error || !device) {
    return (
      <Card>
        <Alert type="error" title={error ?? "设备不存在"} showIcon style={{ marginBottom: 16 }} />
        <Link href="/devices">
          <Button>返回设备列表</Button>
        </Link>
      </Card>
    );
  }

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <Card
        title={
          <Space>
            {device.name}
            <Tag>{device.deviceCode}</Tag>
          </Space>
        }
        extra={
          <Link href="/devices">
            <Button>返回列表</Button>
          </Link>
        }
      >
        <Descriptions
          column={{ xs: 1, sm: 2 }}
          items={[
            { key: "deviceCode", label: "设备编码", children: device.deviceCode },
            { key: "name", label: "设备名称", children: device.name },
            { key: "deviceType", label: "设备类型", children: device.deviceType },
            { key: "thingName", label: "Thing Name", children: device.thingName },
            { key: "vendor", label: "厂商", children: device.vendor || "-" },
            { key: "model", label: "型号", children: device.model || "-" },
            {
              key: "firmwareVersion",
              label: "固件版本",
              children: device.firmwareVersion || "-",
            },
            {
              key: "connectionStatus",
              label: "在线状态",
              children: <Tag>{connectionLabels[device.connectionStatus] ?? device.connectionStatus}</Tag>,
            },
            {
              key: "status",
              label: "状态",
              children:
                device.status === "disabled" ? <Tag>已停用</Tag> : <Tag color="green">启用</Tag>,
            },
            { key: "createdAt", label: "登记时间", children: formatTime(device.createdAt) },
            { key: "updatedAt", label: "更新时间", children: formatTime(device.updatedAt) },
          ]}
        />
      </Card>

      <Card title="监控数据">
        <Typography.Paragraph type="secondary">
          实时指标、历史趋势与 Shadow 配置状态将在后续里程碑接入（遥测 W5、Shadow W6、在线状态 W8）。
        </Typography.Paragraph>
      </Card>
    </Space>
  );
}
