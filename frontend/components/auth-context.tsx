"use client";

import { createContext, useContext } from "react";
import type { User } from "@/services/api";

export const ROLE_LABELS: Record<string, string> = {
  admin: "平台管理员",
  operator: "设备运维人员",
  viewer: "只读观察者",
};

export const UserContext = createContext<User | null>(null);

export function useCurrentUser(): User {
  const user = useContext(UserContext);
  if (!user) {
    throw new Error("useCurrentUser must be used inside the devices layout");
  }
  return user;
}
