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

export type ConfigJobStatus =
  | "PENDING"
  | "SUBMITTING"
  | "SENT"
  | "APPLIED"
  | "FAILED"
  | "TIMED_OUT"
  | "CANCELLED";

export type DesiredConfig = {
  schemaVersion: number;
  revision: number;
  samplingIntervalSec: number;
  temperatureHighC: number;
  vibrationHighMmS: number;
  operatingMode: string;
};

export type ConfigJob = {
  id: string;
  organizationId: string;
  deviceId: string;
  revision: number;
  desiredConfig: DesiredConfig;
  status: ConfigJobStatus;
  shadowVersion: number | null;
  requestedBy: string | null;
  errorCode: string | null;
  errorMessage: string | null;
  createdAt: string;
  updatedAt: string;
  completedAt: string | null;
  sentAt: string | null;
};

export type ConfigJobListParams = {
  page?: number;
  pageSize?: number;
  deviceId?: string;
  status?: string;
};

export type ConfigJobListResult = {
  items: ConfigJob[];
  page: number;
  pageSize: number;
  total: number;
};

export type CreateConfigJobInput = {
  samplingIntervalSec: number;
  temperatureHighC: number;
  vibrationHighMmS: number;
  operatingMode: string;
};

export type ShadowDocument = {
  version: number;
  state: {
    desired?: { config?: DesiredConfig };
    reported?: {
      config?: DesiredConfig;
      runtime?: { status?: string; firmwareVersion?: string; uptimeSec?: number };
      configApply?: {
        status?: string;
        appliedRevision?: number;
        appliedAt?: string;
      };
    };
  };
};

export type TelemetryPoint = {
  id: number;
  eventId: string;
  bootId: string;
  sequence: number;
  occurredAt: string;
  receivedAt: string;
  temperatureC: number;
  humidityPct: number;
  vibrationMmS: number;
  voltageV: number;
  operatingState: string;
};

export type TelemetryQueryParams = {
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
};

export type TelemetryQueryResult = {
  items: TelemetryPoint[];
  page: number;
  pageSize: number;
  total: number;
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
  getShadow: (id: string) =>
    request<{ shadow: ShadowDocument }>(`/devices/${id}/shadow`),
  telemetry: (id: string, params: TelemetryQueryParams = {}) =>
    request<TelemetryQueryResult>(
      `/devices/${id}/telemetry${toQuery({
        from: params.from,
        to: params.to,
        page: params.page,
        pageSize: params.pageSize,
      })}`,
    ),
};

export const configJobApi = {
  create: (deviceId: string, input: CreateConfigJobInput) =>
    request<{ configJob: ConfigJob }>(`/devices/${deviceId}/config-jobs`, {
      method: "POST",
      body: JSON.stringify(input),
    }),
  get: (id: string) => request<{ configJob: ConfigJob }>(`/config-jobs/${id}`),
  list: (params: ConfigJobListParams = {}) =>
    request<ConfigJobListResult>(
      `/config-jobs${toQuery({
        page: params.page,
        pageSize: params.pageSize,
        deviceId: params.deviceId,
        status: params.status,
      })}`,
    ),
};
