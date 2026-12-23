export type User = {
  id: string;
  organizationId: string;
  username: string;
  displayName: string;
  roles: string[];
};

export type Device = {
  id: string;
  organizationId: string;
  deviceCode: string;
  name: string;
  deviceType: string;
  vendor: string;
  model: string;
  firmwareVersion: string;
  thingName: string;
  connectionStatus: "ONLINE" | "OFFLINE" | "UNKNOWN";
  status: "active" | "disabled";
  createdAt: string;
  updatedAt: string;
};

export type DeviceListParams = {
  page?: number;
  pageSize?: number;
  code?: string;
  name?: string;
  deviceType?: string;
  connectionStatus?: string;
};

export type DeviceListResult = {
  items: Device[];
  page: number;
  pageSize: number;
  total: number;
};

export type CreateDeviceInput = {
  deviceCode: string;
  name: string;
  deviceType: string;
  vendor?: string;
  model?: string;
  firmwareVersion?: string;
  thingName: string;
};

export type UpdateDeviceInput = {
  name?: string;
  deviceType?: string;
  vendor?: string;
  model?: string;
  firmwareVersion?: string;
};

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, {
      ...init,
      credentials: "include",
      headers: {
        "Content-Type": "application/json",
        ...(init?.headers ?? {}),
      },
    });
  } catch {
    throw new ApiError(0, "NETWORK_ERROR", "网络异常，请检查服务是否可用");
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const payload = await res.json().catch(() => null);
  if (!res.ok) {
    const err = payload?.error;
    throw new ApiError(
      res.status,
      err?.code ?? "UNKNOWN_ERROR",
      err?.message ?? "请求失败",
    );
  }
  return payload as T;
}

function toQuery(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") {
      search.set(key, String(value));
    }
  }
  const query = search.toString();
  return query ? `?${query}` : "";
}

export const authApi = {
  login: (username: string, password: string) =>
    request<{ user: User }>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request<undefined>("/auth/logout", { method: "POST" }),
  me: () => request<{ user: User }>("/auth/me"),
};

export const deviceApi = {
  list: (params: DeviceListParams = {}) =>
    request<DeviceListResult>(
      `/devices${toQuery({
        page: params.page,
        pageSize: params.pageSize,
        code: params.code,
        name: params.name,
        deviceType: params.deviceType,
        connectionStatus: params.connectionStatus,
      })}`,
    ),
  get: (id: string) => request<{ device: Device }>(`/devices/${id}`),
  create: (input: CreateDeviceInput) =>
    request<{ device: Device }>("/devices", {
      method: "POST",
      body: JSON.stringify(input),
    }),
  update: (id: string, input: UpdateDeviceInput) =>
    request<{ device: Device }>(`/devices/${id}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    }),
  disable: (id: string) =>
    request<{ device: Device }>(`/devices/${id}/disable`, { method: "POST" }),
};
