"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Alert, Button, Layout, Space, Spin, Tag, Typography } from "antd";
import { ApiError, authApi, User } from "@/services/api";
import { ROLE_LABELS, UserContext } from "@/components/auth-context";

export default function AppShell({ children }: { children: React.ReactNode }) {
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
      <main
        style={{
          minHeight: "100vh",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
        }}
      >
        <Spin />
      </main>
    );
  }

  return (
    <UserContext.Provider value={user}>
      <Layout style={{ minHeight: "100vh", background: "#f5f5f5" }}>
        <Layout.Header
          style={{
            background: "#fff",
            borderBottom: "1px solid #f0f0f0",
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            padding: "0 24px",
            lineHeight: "normal",
          }}
        >
          <Space size="large">
            <Typography.Title level={4} style={{ margin: 0 }}>
              EdgeFleet IoT
            </Typography.Title>
            <Link href="/devices">设备列表</Link>
            <Link href="/config-jobs">配置任务</Link>
          </Space>
          <Space wrap>
            <span>{user.displayName || user.username}</span>
            {user.roles.map((role) => (
              <Tag key={role}>{ROLE_LABELS[role] ?? role}</Tag>
            ))}
            <Button onClick={handleLogout}>退出登录</Button>
          </Space>
        </Layout.Header>
        <Layout.Content
          style={{ padding: 24, maxWidth: 1200, width: "100%", margin: "0 auto" }}
        >
          {children}
        </Layout.Content>
      </Layout>
    </UserContext.Provider>
  );
}
