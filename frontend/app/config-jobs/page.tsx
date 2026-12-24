"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { App, Button, Card, Select, Space, Table, Tag, Typography } from "antd";
import type { TableProps } from "antd";
import { ApiError, ConfigJob, Device, configJobApi, deviceApi } from "@/services/api";
import { CONFIG_JOB_STATUS_META } from "@/components/config-status";

function formatTime(value: string) {
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

export default function ConfigJobsPage() {
  const { message } = App.useApp();
  const [items, setItems] = useState<ConfigJob[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [status, setStatus] = useState<string | undefined>(undefined);
  const [loading, setLoading] = useState(false);
  const [deviceMap, setDeviceMap] = useState<Record<string, Device>>({});

  useEffect(() => {
    let cancelled = false;
    deviceApi
      .list({ page: 1, pageSize: 100 })
      .then((res) => {
        if (cancelled) return;
        const map: Record<string, Device> = {};
        res.items.forEach((d) => {
          map[d.id] = d;
        });
        setDeviceMap(map);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await configJobApi.list({ page, pageSize, status });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      message.error(err instanceof ApiError ? err.message : "加载配置任务失败");
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, pageSize, status]);

  useEffect(() => {
    void load();
  }, [load]);

  const columns: TableProps<ConfigJob>["columns"] = [
    {
      title: "设备",
      key: "device",
      render: (_, record) => {
        const d = deviceMap[record.deviceId];
        if (d) {
          return (
            <Link href={`/devices/${d.id}/config`}>
              {d.deviceCode} / {d.name}
            </Link>
          );
        }
        return record.deviceId.slice(0, 8);
      },
    },
    { title: "revision", dataIndex: "revision", width: 90 },
    {
      title: "状态",
      dataIndex: "status",
      width: 110,
      render: (value: string) => {
        const meta = CONFIG_JOB_STATUS_META[value] ?? { label: value, color: "default" };
        return <Tag color={meta.color}>{meta.label}</Tag>;
      },
    },
    {
      title: "Shadow 版本",
      dataIndex: "shadowVersion",
      width: 110,
      render: (value: number | null) => value ?? "-",
    },
    {
      title: "请求时间",
      dataIndex: "createdAt",
      render: (value: string) => formatTime(value),
    },
    {
      title: "完成时间",
      dataIndex: "completedAt",
      render: (value: string | null) => (value ? formatTime(value) : "-"),
    },
    {
      title: "错误信息",
      key: "error",
      render: (_, record) =>
        record.errorCode ? (
          <Typography.Text type="danger">
            {record.errorCode}: {record.errorMessage ?? ""}
          </Typography.Text>
        ) : (
          "-"
        ),
    },
  ];

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <Card
        title="配置任务"
        extra={
          <Space>
            <Select
              allowClear
              placeholder="全部状态"
              style={{ width: 140 }}
              value={status}
              onChange={(value) => {
                setStatus(value);
                setPage(1);
              }}
              options={Object.entries(CONFIG_JOB_STATUS_META).map(([value, meta]) => ({
                value,
                label: meta.label,
              }))}
            />
            <Button onClick={() => void load()}>刷新</Button>
          </Space>
        }
      >
        <Table<ConfigJob>
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={items}
          scroll={{ x: 900 }}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: (nextPage, nextPageSize) => {
              setPage(nextPageSize === pageSize ? nextPage : 1);
              setPageSize(nextPageSize);
            },
          }}
        />
      </Card>
    </Space>
  );
}
