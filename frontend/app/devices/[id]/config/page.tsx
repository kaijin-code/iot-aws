"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import {
  Alert,
  App,
  Button,
  Card,
  Descriptions,
  Form,
  InputNumber,
  Select,
  Space,
  Spin,
  Tag,
  Typography,
} from "antd";
import {
  ApiError,
  ConfigJob,
  CreateConfigJobInput,
  Device,
  ShadowDocument,
  configJobApi,
  deviceApi,
} from "@/services/api";
import { useCurrentUser } from "@/components/auth-context";
import { CONFIG_JOB_STATUS_META, OPERATING_MODE_OPTIONS } from "@/components/config-status";

const TERMINAL_STATUSES = ["APPLIED", "FAILED", "TIMED_OUT", "CANCELLED"];
const DEFAULT_CONFIG: CreateConfigJobInput = {
  samplingIntervalSec: 60,
  temperatureHighC: 80,
  vibrationHighMmS: 5,
  operatingMode: "normal",
};

function formatTime(value: string) {
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

export default function DeviceConfigPage() {
  const params = useParams<{ id: string }>();
  const user = useCurrentUser();
  const canSubmit = user.roles.includes("admin") || user.roles.includes("operator");
  const { message } = App.useApp();
  const [form] = Form.useForm<CreateConfigJobInput>();

  const [device, setDevice] = useState<Device | null>(null);
  const [shadow, setShadow] = useState<ShadowDocument | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [job, setJob] = useState<ConfigJob | null>(null);
  const cancelledRef = useRef(false);

  useEffect(() => {
    return () => {
      cancelledRef.current = true;
    };
  }, []);

  const loadShadow = useCallback(async () => {
    try {
      const res = await deviceApi.getShadow(params.id);
      setShadow(res.shadow);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setShadow(null);
        return;
      }
      throw err;
    }
  }, [params.id]);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError(null);
    (async () => {
      try {
        const devRes = await deviceApi.get(params.id);
        if (!active) return;
        setDevice(devRes.device);

        let currentShadow: ShadowDocument | null = null;
        try {
          const sh = await deviceApi.getShadow(params.id);
          currentShadow = sh.shadow;
        } catch (err) {
          if (!(err instanceof ApiError && err.status === 404)) {
            throw err;
          }
        }
        if (!active) return;
        setShadow(currentShadow);

        const desired = currentShadow?.state?.desired?.config;
        form.setFieldsValue({
          samplingIntervalSec: desired?.samplingIntervalSec ?? DEFAULT_CONFIG.samplingIntervalSec,
          temperatureHighC: desired?.temperatureHighC ?? DEFAULT_CONFIG.temperatureHighC,
          vibrationHighMmS: desired?.vibrationHighMmS ?? DEFAULT_CONFIG.vibrationHighMmS,
          operatingMode: desired?.operatingMode ?? DEFAULT_CONFIG.operatingMode,
        });
      } catch (err) {
        if (active) setError(err instanceof ApiError ? err.message : "加载设备配置失败");
      } finally {
        if (active) setLoading(false);
      }
    })();
    return () => {
      active = false;
    };
  }, [params.id, form]);

  const onSubmit = async (values: CreateConfigJobInput) => {
    setSubmitting(true);
    try {
      const res = await configJobApi.create(params.id, values);
      setJob(res.configJob);
      message.success(`配置任务已提交（revision ${res.configJob.revision}）`);

      let current = res.configJob;
      for (let i = 0; i < 40; i++) {
        if (TERMINAL_STATUSES.includes(current.status) || cancelledRef.current) break;
        await new Promise((resolve) => setTimeout(resolve, 1500));
        if (cancelledRef.current) break;
        const polled = await configJobApi.get(current.id);
        current = polled.configJob;
        setJob(current);
      }

      if (!cancelledRef.current) {
        await loadShadow();
        if (current.status === "APPLIED") {
          message.success("设备已应用配置");
        } else if (["PENDING", "SUBMITTING", "SENT"].includes(current.status)) {
          message.info("配置已下发，正在等待设备应用（可能离线，稍后刷新查看）");
        } else {
          message.warning(`配置任务结束：${current.status}`);
        }
      }
    } catch (err) {
      message.error(err instanceof ApiError ? err.message : "提交配置任务失败");
    } finally {
      setSubmitting(false);
    }
  };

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

  const desired = shadow?.state?.desired?.config;
  const reported = shadow?.state?.reported;
  const statusMeta = job
    ? CONFIG_JOB_STATUS_META[job.status] ?? { label: job.status, color: "default" }
    : null;

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <Card
        title={`远程配置 - ${device.name}（${device.deviceCode}）`}
        extra={
          <Space>
            <Link href={`/devices/${device.id}`}>
              <Button>设备详情</Button>
            </Link>
            <Link href="/devices">
              <Button>返回列表</Button>
            </Link>
          </Space>
        }
      >
        {!canSubmit ? (
          <Alert
            type="info"
            showIcon
            title="当前角色为只读观察者，不能提交配置任务"
            style={{ marginBottom: 16 }}
          />
        ) : null}
        {device.status === "disabled" ? (
          <Alert
            type="warning"
            showIcon
            title="设备已停用，不能创建新的配置任务"
            style={{ marginBottom: 16 }}
          />
        ) : null}

        <Typography.Title level={5}>当前 Shadow 状态</Typography.Title>
        {shadow ? (
          <Descriptions
            column={{ xs: 1, sm: 2 }}
            size="small"
            items={[
              { key: "version", label: "Shadow 版本", children: shadow.version },
              { key: "desiredRev", label: "Desired revision", children: desired?.revision ?? "-" },
              {
                key: "desiredFields",
                label: "Desired 配置",
                children: desired
                  ? `${desired.samplingIntervalSec}s / ${desired.temperatureHighC}°C / ${desired.vibrationHighMmS}mm/s / ${desired.operatingMode}`
                  : "-",
              },
              {
                key: "reportedRev",
                label: "Reported revision",
                children: reported?.config?.revision ?? "-",
              },
              {
                key: "reportedFields",
                label: "Reported 配置",
                children: reported?.config
                  ? `${reported.config.samplingIntervalSec}s / ${reported.config.temperatureHighC}°C / ${reported.config.vibrationHighMmS}mm/s / ${reported.config.operatingMode}`
                  : "-",
              },
              {
                key: "configApply",
                label: "应用结果",
                children: reported?.configApply
                  ? `${reported.configApply.status ?? "-"}（appliedRevision=${reported.configApply.appliedRevision ?? "-"}${
                      reported.configApply.appliedAt ? `，${formatTime(reported.configApply.appliedAt)}` : ""
                    }）`
                  : "-",
              },
            ]}
          />
        ) : (
          <Typography.Paragraph type="secondary">
            该设备暂无 Shadow 配置（尚未下发过远程配置）。
          </Typography.Paragraph>
        )}
      </Card>

      <Card title="提交期望配置（Desired）">
        <Form<CreateConfigJobInput>
          form={form}
          layout="vertical"
          onFinish={onSubmit}
          requiredMark={false}
          disabled={!canSubmit || device.status === "disabled"}
          style={{ maxWidth: 480 }}
        >
          <Form.Item
            label="采样间隔（秒）"
            name="samplingIntervalSec"
            rules={[{ required: true, message: "请输入采样间隔" }]}
          >
            <InputNumber min={5} max={3600} precision={0} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label="温度阈值（°C）"
            name="temperatureHighC"
            rules={[{ required: true, message: "请输入温度阈值" }]}
          >
            <InputNumber min={0} max={150} step={0.5} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label="振动阈值（mm/s）"
            name="vibrationHighMmS"
            rules={[{ required: true, message: "请输入振动阈值" }]}
          >
            <InputNumber min={0} max={50} step={0.5} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label="运行模式"
            name="operatingMode"
            rules={[{ required: true, message: "请选择运行模式" }]}
          >
            <Select options={OPERATING_MODE_OPTIONS} />
          </Form.Item>
          <Form.Item style={{ marginBottom: 0 }}>
            <Button type="primary" htmlType="submit" loading={submitting}>
              提交配置任务
            </Button>
          </Form.Item>
        </Form>
      </Card>

      {job && statusMeta ? (
        <Card title="最新配置任务">
          <Descriptions
            column={{ xs: 1, sm: 2 }}
            size="small"
            items={[
              { key: "id", label: "任务 ID", children: job.id },
              { key: "revision", label: "revision", children: job.revision },
              {
                key: "status",
                label: "状态",
                children: <Tag color={statusMeta.color}>{statusMeta.label}</Tag>,
              },
              { key: "shadowVersion", label: "Shadow 版本", children: job.shadowVersion ?? "-" },
              { key: "createdAt", label: "提交时间", children: formatTime(job.createdAt) },
              { key: "sentAt", label: "下发时间", children: job.sentAt ? formatTime(job.sentAt) : "-" },
              {
                key: "completedAt",
                label: "完成时间",
                children: job.completedAt ? formatTime(job.completedAt) : "-",
              },
              {
                key: "error",
                label: "错误信息",
                children: job.errorCode ? `${job.errorCode}: ${job.errorMessage ?? ""}` : "-",
              },
            ]}
          />
        </Card>
      ) : null}
    </Space>
  );
}
