"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { Alert, Button, Card, Descriptions, Space, Spin, Tag, Typography } from "antd";
import { ApiError, Device, ShadowDocument, deviceApi } from "@/services/api";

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
  const [shadow, setShadow] = useState<ShadowDocument | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    deviceApi
      .get(params.id)
      .then((res) => {
        if (cancelled) return;
        setDevice(res.device);
        deviceApi
          .getShadow(params.id)
          .then((sh) => {
            if (!cancelled) setShadow(sh.shadow);
          })
          .catch(() => {
            if (!cancelled) setShadow(null);
          });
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
          <Space>
            <Link href={`/devices/${device.id}/config`}>
              <Button type="primary">远程配置</Button>
            </Link>
            <Link href="/devices">
              <Button>返回列表</Button>
            </Link>
          </Space>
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

      <Card title="Shadow 状态">
        {shadow ? (
          <Descriptions
            column={{ xs: 1, sm: 2 }}
            size="small"
            items={[
              { key: "version", label: "Shadow 版本", children: shadow.version },
              {
                key: "desired",
                label: "Desired revision",
                children: shadow.state.desired?.config?.revision ?? "-",
              },
              {
                key: "reported",
                label: "Reported revision",
                children: shadow.state.reported?.config?.revision ?? "-",
              },
              {
                key: "apply",
                label: "应用结果",
                children: shadow.state.reported?.configApply
                  ? `${shadow.state.reported.configApply.status ?? "-"}（appliedRevision=${
                      shadow.state.reported.configApply.appliedRevision ?? "-"
                    }）`
                  : "-",
              },
            ]}
          />
        ) : (
          <Typography.Paragraph type="secondary">
            暂无 Shadow 配置（尚未下发过远程配置）。
          </Typography.Paragraph>
        )}
      </Card>

      <Card title="监控数据">
        <Typography.Paragraph type="secondary">
          实时指标与历史趋势将在 W8 接入（遥测数据已入库）。
        </Typography.Paragraph>
      </Card>
    </Space>
  );
}
