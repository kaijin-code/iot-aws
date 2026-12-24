export const CONFIG_JOB_STATUS_META: Record<
  string,
  { label: string; color: string }
> = {
  PENDING: { label: "待提交", color: "default" },
  SUBMITTING: { label: "提交中", color: "processing" },
  SENT: { label: "已下发", color: "blue" },
  APPLIED: { label: "已应用", color: "green" },
  FAILED: { label: "失败", color: "red" },
  TIMED_OUT: { label: "超时", color: "orange" },
  CANCELLED: { label: "已被取代", color: "default" },
};

export const OPERATING_MODE_OPTIONS = [
  { value: "normal", label: "normal（正常）" },
  { value: "eco", label: "eco（节能）" },
  { value: "maintenance", label: "maintenance（维护）" },
];
