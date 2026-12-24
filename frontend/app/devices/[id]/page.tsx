"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { Alert, Button, Card, Descriptions, Select, Space, Spin, Tag, Typography } from "antd";
import { ApiError, Device, ShadowDocument, TelemetryPoint, deviceApi } from "@/services/api";
import MetricTrendChart from "@/components/MetricTrendChart";

function formatTime(value: string) {
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

const connectionLabels: Record<string, string> = {
  ONLINE: "在线",
  OFFLINE: "离线",
  UNKNOWN: "未知",
};

const RANGE_OPTIONS = [
  { value: "1h", label: "最近 1 小时", ms: 3600_000 },
  { value: "24h", label: "最近 24 小时", ms: 86400_000 },
  { value: "7d", label: "最近 7 天", ms: 7 * 86400_000 },
  { value: "all", label: "全部", ms: 0 },
];

export default function DeviceDetailPage() {
  const params = useParams<{ id: string }>();
  const [device, setDevice] = useState<Device | null>(null);
  const [shadow, setShadow] = useState<ShadowDocument | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [points, setPoints] = useState<TelemetryPoint[]>([]);
  const [telemetryTotal, setTelemetryTotal] = useState(0);
  const [telemetryLoading, setTelemetryLoading] = useState(false);
  const [range, setRange] = useState("24h");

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

  const loadTelemetry = useCallback(async () => {
    setTelemetryLoading(true);
    try {
      const option = RANGE_OPTIONS.find((o) => o.value === range);
      const from =
        option && option.ms > 0 ? new Date(Date.now() - option.ms).toISOString() : undefined;
      const res = await deviceApi.telemetry(params.id, { from, pageSize: 200 });
      setPoints(res.items);
      setTelemetryTotal(res.total);
    } catch {
      setPoints([]);
      setTelemetryTotal(0);
    } finally {
      setTelemetryLoading(false);
    }
  }, [params.id, range]);

  useEffect(() => {
    if (!loading && device) {
      void loadTelemetry();
    }
  }, [loading, device, loadTelemetry]);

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

  const latest = points[0];
  const ascending = [...points].reverse();
  const trendPoints = (getter: (p: TelemetryPoint) => number) =>
    ascending.map((p) => ({ t: Date.parse(p.occurredAt), v: getter(p) }));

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
              children: (
                <Tag color={device.connectionStatus === "ONLINE" ? "green" : device.connectionStatus === "OFFLINE" ? "red" : "default"}>
                  {connectionLabels[device.connectionStatus] ?? device.connectionStatus}
                </Tag>
              ),
            },
            {
              key: "status",
              label: "设备状态",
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

      <Card
        title="设备监控"
        extra={
          <Select
            value={range}
            onChange={setRange}
            options={RANGE_OPTIONS.map(({ value, label }) => ({ value, label }))}
            style={{ width: 140 }}
          />
        }
      >
        {telemetryLoading ? (
          <div style={{ padding: 24, textAlign: "center" }}>
            <Spin />
          </div>
        ) : !latest ? (
          <Typography.Paragraph type="secondary">该时间范围内暂无遥测数据</Typography.Paragraph>
        ) : (
          <>
            <Descriptions
              column={{ xs: 1, sm: 2, md: 3 }}
              size="small"
              items={[
                { key: "occurredAt", label: "最近采集时间", children: formatTime(latest.occurredAt) },
                { key: "receivedAt", label: "云端接收时间", children: formatTime(latest.receivedAt) },
                { key: "operatingState", label: "运行状态", children: latest.operatingState || "-" },
                { key: "temperature", label: "温度", children: `${latest.temperatureC.toFixed(2)} °C` },
                { key: "humidity", label: "湿度", children: `${latest.humidityPct.toFixed(2)} %` },
                { key: "vibration", label: "振动", children: `${latest.vibrationMmS.toFixed(3)} mm/s` },
                { key: "voltage", label: "电压", children: `${latest.voltageV.toFixed(2)} V` },
                {
                  key: "rangeCount",
                  label: "范围内数据点",
                  children: `${points.length}（累计 ${telemetryTotal} 条）`,
                },
              ]}
            />
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))",
                gap: 16,
                marginTop: 16,
              }}
            >
              <MetricTrendChart
                title="温度"
                unit="°C"
                color="#fa541c"
                points={trendPoints((p) => p.temperatureC)}
              />
              <MetricTrendChart
                title="湿度"
                unit="%"
                color="#13c2c2"
                points={trendPoints((p) => p.humidityPct)}
              />
              <MetricTrendChart
                title="振动"
                unit="mm/s"
                color="#722ed1"
                decimals={3}
                points={trendPoints((p) => p.vibrationMmS)}
              />
              <MetricTrendChart
                title="电压"
                unit="V"
                color="#1677ff"
                points={trendPoints((p) => p.voltageV)}
              />
            </div>
          </>
        )}
      </Card>
    </Space>
  );
}
