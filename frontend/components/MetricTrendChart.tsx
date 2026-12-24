"use client";

import { Card, Typography } from "antd";

export type TrendPoint = {
  t: number;
  v: number;
};

export default function MetricTrendChart({
  title,
  unit,
  points,
  color = "#1677ff",
  decimals = 2,
}: {
  title: string;
  unit: string;
  points: TrendPoint[];
  color?: string;
  decimals?: number;
}) {
  if (points.length === 0) {
    return (
      <Card size="small" title={title}>
        <Typography.Text type="secondary">暂无数据</Typography.Text>
      </Card>
    );
  }

  const W = 320;
  const H = 120;
  const padL = 42;
  const padR = 12;
  const padT = 12;
  const padB = 22;

  const values = points.map((p) => p.v);
  let min = Math.min(...values);
  let max = Math.max(...values);
  if (min === max) {
    min -= 1;
    max += 1;
  }
  const pad = (max - min) * 0.1;
  min -= pad;
  max += pad;

  const t0 = points[0].t;
  const t1 = points[points.length - 1].t;
  const x = (t: number) =>
    t1 === t0
      ? padL + (W - padL - padR) / 2
      : padL + ((t - t0) / (t1 - t0)) * (W - padL - padR);
  const y = (v: number) => padT + (1 - (v - min) / (max - min)) * (H - padT - padB);
  const polyline = points.map((p) => `${x(p.t).toFixed(1)},${y(p.v).toFixed(1)}`).join(" ");
  const latest = points[points.length - 1].v;

  return (
    <Card size="small" title={title}>
      <div style={{ marginBottom: 4 }}>
        <Typography.Text strong style={{ fontSize: 18 }}>
          {latest.toFixed(decimals)}
        </Typography.Text>{" "}
        <Typography.Text type="secondary">{unit}</Typography.Text>
      </div>
      <svg viewBox={`0 0 ${W} ${H}`} style={{ width: "100%", height: 120 }} role="img" aria-label={title}>
        <line x1={padL} y1={H - padB} x2={W - padR} y2={H - padB} stroke="#e8e8e8" />
        <line x1={padL} y1={padT} x2={padL} y2={H - padB} stroke="#e8e8e8" />
        <text x={4} y={padT + 4} fontSize={10} fill="#8c8c8c">
          {max.toFixed(decimals)}
        </text>
        <text x={4} y={H - padB} fontSize={10} fill="#8c8c8c">
          {min.toFixed(decimals)}
        </text>
        <polyline fill="none" stroke={color} strokeWidth={2} points={polyline} />
        {points.length === 1 ? <circle cx={x(t0)} cy={y(values[0])} r={3} fill={color} /> : null}
        <text x={padL} y={H - 6} fontSize={10} fill="#8c8c8c">
          {new Date(t0).toLocaleTimeString("zh-CN", { hour12: false })}
        </text>
        <text x={W - padR} y={H - 6} fontSize={10} fill="#8c8c8c" textAnchor="end">
          {new Date(t1).toLocaleTimeString("zh-CN", { hour12: false })}
        </text>
      </svg>
    </Card>
  );
}
