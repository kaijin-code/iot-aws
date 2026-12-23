"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Alert, Button, Card, Descriptions, Space, Tag, Typography } from "antd";
import { ApiError, authApi, User } from "@/services/api";

const roleLabels: Record<string, string> = {
  admin: "平台管理员",
  operator: "设备运维人员",
  viewer: "只读观察者",
};

export default function DevicesPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    authApi
      .me()
      .then((res) => {
        if (!cancelled) setUser(res.user);
      })
      .catch((err) => {
        if (cancelled) return;
        if (err instanceof ApiError && err.status === 401) {
          router.replace("/login");
          return;
        }
        setError("加载用户信息失败，请稍后重试");
      });
    return () => {
      cancelled = true;
    };
  }, [router]);

  const handleLogout = async () => {
    try {
      await authApi.logout();
    } finally {
      router.replace("/login");
    }
  };

  if (error) {
    return (
      <main style={{ padding: 48 }}>
        <Alert type="error" title={error} showIcon />
      </main>
    );
  }

  if (!user) {
    return (
      <main style={{ padding: 48 }}>
        <Typography.Text type="secondary">加载中...</Typography.Text>
      </main>
    );
  }

  return (
    <main style={{ padding: 24, maxWidth: 960, margin: "0 auto" }}>
      <Space
        style={{ width: "100%", justifyContent: "space-between", marginBottom: 16 }}
        wrap
      >
        <Typography.Title level={4} style={{ margin: 0 }}>
          EdgeFleet IoT
        </Typography.Title>
        <Space wrap>
          <span>{user.displayName || user.username}</span>
          {user.roles.map((role) => (
            <Tag key={role}>{roleLabels[role] ?? role}</Tag>
          ))}
          <Button onClick={handleLogout}>退出登录</Button>
        </Space>
      </Space>

      <Card title="设备列表">
        <Typography.Paragraph type="secondary">
          设备台账与列表将在 W2 实现。当前已完成：登录、会话 Cookie、角色鉴权基座。
        </Typography.Paragraph>
        <Descriptions
          column={1}
          size="small"
          items={[
            { key: "username", label: "用户名", children: user.username },
            { key: "organization", label: "组织 ID", children: user.organizationId },
            { key: "roles", label: "角色", children: user.roles.join(", ") },
          ]}
        />
      </Card>
    </main>
  );
}
