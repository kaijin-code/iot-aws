"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { App, Button, Card, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag } from "antd";
import type { TableProps } from "antd";
import {
  ApiError,
  CreateDeviceInput,
  Device,
  UpdateDeviceInput,
  deviceApi,
} from "@/services/api";
import { useCurrentUser } from "@/components/auth-context";

type FilterValues = {
  code?: string;
  name?: string;
  deviceType?: string;
  connectionStatus?: string;
};

const connectionMeta: Record<Device["connectionStatus"], { label: string; color: string }> = {
  ONLINE: { label: "在线", color: "green" },
  OFFLINE: { label: "离线", color: "red" },
  UNKNOWN: { label: "未知", color: "default" },
};

export default function DevicesPage() {
  const user = useCurrentUser();
  const isAdmin = user.roles.includes("admin");
  const { message } = App.useApp();

  const [filterForm] = Form.useForm<FilterValues>();
  const [deviceForm] = Form.useForm<CreateDeviceInput>();

  const [items, setItems] = useState<Device[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [filters, setFilters] = useState<FilterValues>({});
  const [loading, setLoading] = useState(false);

  const [modalMode, setModalMode] = useState<"create" | "edit" | null>(null);
  const [editing, setEditing] = useState<Device | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await deviceApi.list({ page, pageSize, ...filters });
      setItems(res.items);
      setTotal(res.total);
    } catch (err) {
      message.error(err instanceof ApiError ? err.message : "加载设备列表失败");
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, pageSize, filters]);

  useEffect(() => {
    void load();
  }, [load]);

  const onSearch = (values: FilterValues) => {
    setPage(1);
    setFilters({
      code: values.code?.trim() || undefined,
      name: values.name?.trim() || undefined,
      deviceType: values.deviceType?.trim() || undefined,
      connectionStatus: values.connectionStatus || undefined,
    });
  };

  const onReset = () => {
    filterForm.resetFields();
    setPage(1);
    setFilters({});
  };

  const openCreate = () => {
    setEditing(null);
    deviceForm.resetFields();
    setModalMode("create");
  };

  const openEdit = (device: Device) => {
    setEditing(device);
    deviceForm.setFieldsValue({
      deviceCode: device.deviceCode,
      name: device.name,
      deviceType: device.deviceType,
      vendor: device.vendor,
      model: device.model,
      firmwareVersion: device.firmwareVersion,
      thingName: device.thingName,
    });
    setModalMode("edit");
  };

  const closeModal = () => {
    setModalMode(null);
    setEditing(null);
    deviceForm.resetFields();
  };

  const onSubmit = async (values: CreateDeviceInput) => {
    setSaving(true);
    try {
      if (modalMode === "edit" && editing) {
        const payload: UpdateDeviceInput = {
          name: values.name,
          deviceType: values.deviceType,
          vendor: values.vendor ?? "",
          model: values.model ?? "",
          firmwareVersion: values.firmwareVersion ?? "",
        };
        await deviceApi.update(editing.id, payload);
        message.success("设备信息已更新");
      } else {
        await deviceApi.create(values);
        message.success("设备登记成功");
        setPage(1);
      }
      closeModal();
      await load();
    } catch (err) {
      message.error(err instanceof ApiError ? err.message : "保存失败，请稍后重试");
    } finally {
      setSaving(false);
    }
  };

  const onDisable = async (device: Device) => {
    try {
      await deviceApi.disable(device.id);
      message.success("设备已停用");
      await load();
    } catch (err) {
      message.error(err instanceof ApiError ? err.message : "停用失败");
    }
  };

  const columns: TableProps<Device>["columns"] = [
    {
      title: "设备编码",
      dataIndex: "deviceCode",
      render: (value: string, record) => (
        <Link href={`/devices/${record.id}`}>{value}</Link>
      ),
    },
    {
      title: "名称",
      dataIndex: "name",
      render: (value: string, record) => (
        <Link href={`/devices/${record.id}`}>{value}</Link>
      ),
    },
    { title: "类型", dataIndex: "deviceType" },
    {
      title: "厂商 / 型号",
      key: "vendorModel",
      render: (_, record) => `${record.vendor || "-"} / ${record.model || "-"}`,
    },
    {
      title: "固件版本",
      dataIndex: "firmwareVersion",
      render: (value: string) => value || "-",
    },
    { title: "Thing Name", dataIndex: "thingName" },
    {
      title: "在线状态",
      dataIndex: "connectionStatus",
      render: (value: Device["connectionStatus"]) => {
        const meta = connectionMeta[value] ?? { label: value, color: "default" };
        return <Tag color={meta.color}>{meta.label}</Tag>;
      },
    },
    {
      title: "状态",
      dataIndex: "status",
      render: (value: Device["status"]) =>
        value === "disabled" ? <Tag>已停用</Tag> : <Tag color="green">启用</Tag>,
    },
    {
      title: "操作",
      key: "actions",
      render: (_, record) => (
        <Space size="small">
          <Link href={`/devices/${record.id}`}>详情</Link>
          {isAdmin ? (
            <Button
              type="link"
              size="small"
              style={{ padding: 0 }}
              onClick={() => openEdit(record)}
            >
              编辑
            </Button>
          ) : null}
          {isAdmin && record.status === "active" ? (
            <Popconfirm
              title="确认停用该设备？停用后不能创建新的配置任务。"
              onConfirm={() => onDisable(record)}
            >
              <Button type="link" size="small" danger style={{ padding: 0 }}>
                停用
              </Button>
            </Popconfirm>
          ) : null}
        </Space>
      ),
    },
  ];

  return (
    <Space direction="vertical" size="middle" style={{ width: "100%" }}>
      <Card>
        <Form<FilterValues>
          form={filterForm}
          layout="inline"
          onFinish={onSearch}
          style={{ rowGap: 12 }}
        >
          <Form.Item name="code" label="设备编码">
            <Input allowClear placeholder="模糊匹配" style={{ width: 150 }} />
          </Form.Item>
          <Form.Item name="name" label="名称">
            <Input allowClear placeholder="模糊匹配" style={{ width: 150 }} />
          </Form.Item>
          <Form.Item name="deviceType" label="类型">
            <Input allowClear placeholder="精确匹配" style={{ width: 150 }} />
          </Form.Item>
          <Form.Item name="connectionStatus" label="在线状态">
            <Select
              allowClear
              placeholder="全部"
              style={{ width: 120 }}
              options={[
                { value: "ONLINE", label: "在线" },
                { value: "OFFLINE", label: "离线" },
                { value: "UNKNOWN", label: "未知" },
              ]}
            />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button type="primary" htmlType="submit">
                查询
              </Button>
              <Button onClick={onReset}>重置</Button>
            </Space>
          </Form.Item>
        </Form>
      </Card>

      <Card
        title="设备列表"
        extra={
          isAdmin ? (
            <Button type="primary" onClick={openCreate}>
              登记设备
            </Button>
          ) : null
        }
      >
        <Table<Device>
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={items}
          scroll={{ x: 1000 }}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 台设备`,
            onChange: (nextPage, nextPageSize) => {
              setPage(nextPageSize === pageSize ? nextPage : 1);
              setPageSize(nextPageSize);
            },
          }}
        />
      </Card>

      <Modal
        title={modalMode === "edit" ? "编辑设备" : "登记设备"}
        open={modalMode !== null}
        onCancel={closeModal}
        onOk={() => deviceForm.submit()}
        confirmLoading={saving}
        destroyOnHidden
      >
        <Form<CreateDeviceInput>
          form={deviceForm}
          layout="vertical"
          onFinish={onSubmit}
          requiredMark={false}
        >
          <Form.Item
            label="设备编码"
            name="deviceCode"
            rules={[
              { required: true, message: "请输入设备编码" },
              {
                pattern: /^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$/,
                message: "1～64 位字母、数字或 _ . -，以字母或数字开头",
              },
            ]}
          >
            <Input disabled={modalMode === "edit"} placeholder="例如 DEV-001" />
          </Form.Item>
          <Form.Item
            label="设备名称"
            name="name"
            rules={[{ required: true, message: "请输入设备名称" }, { max: 100 }]}
          >
            <Input placeholder="例如 一号温度传感器" />
          </Form.Item>
          <Form.Item
            label="设备类型"
            name="deviceType"
            rules={[{ required: true, message: "请输入设备类型" }, { max: 64 }]}
          >
            <Input placeholder="例如 temperature-sensor" />
          </Form.Item>
          <Form.Item
            label="Thing Name"
            name="thingName"
            rules={[
              { required: true, message: "请输入 Thing Name" },
              {
                pattern: /^[A-Za-z0-9:_-]{1,128}$/,
                message: "1～128 位字母、数字、冒号、下划线或连字符，不能包含 /",
              },
            ]}
          >
            <Input disabled={modalMode === "edit"} placeholder="例如 ef-sim-temp-001" />
          </Form.Item>
          <Form.Item label="厂商" name="vendor" rules={[{ max: 64 }]}>
            <Input placeholder="可选" />
          </Form.Item>
          <Form.Item label="型号" name="model" rules={[{ max: 64 }]}>
            <Input placeholder="可选" />
          </Form.Item>
          <Form.Item label="固件版本" name="firmwareVersion" rules={[{ max: 64 }]}>
            <Input placeholder="可选，例如 sim-0.1.0" />
          </Form.Item>
        </Form>
      </Modal>
    </Space>
  );
}
