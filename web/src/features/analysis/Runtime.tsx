import { Grid } from "./Tables";

import { fmt, time, type Row } from "../../shared/types";
export function Runtime({ rows }: { rows: Row[] }) {
  const sets = new Map<string, Row[]>();
  for (const e of rows) {
    const key = JSON.stringify([e.Service, e.Resource, e.Name]);
    if (!sets.has(key)) sets.set(key, []);
    sets.get(key)!.push(e);
  }
  return (
    <Grid labels="服务|进程 / 实例|指标|最近值|平均|峰值|趋势（从左到右）|最近采样">
      {Array.from(sets.entries()).map(([key, items]) => {
        const e = items[0],
          values = items.map((i) => i.Value),
          max = Math.max(...values),
          min = Math.min(...values);
        const points = [...items]
          .reverse()
          .map((i) => [
            ((i.At - items[items.length - 1].At) /
              Math.max(1, e.At - items[items.length - 1].At)) *
              178 +
              1,
            30 - ((i.Value - min) / Math.max(max - min, 0.000001)) * 26,
          ]);
        return (
          <tr key={key}>
            <td>{e.Service}</td>
            <td>{e.Resource}</td>
            <td>{e.Name}</td>
            <td>{fmt(e.Value)}</td>
            <td>{fmt(values.reduce((a, b) => a + b, 0) / values.length)}</td>
            <td>{fmt(max)}</td>
            <td>
              <svg width="180" height="34">
                <polyline
                  fill="none"
                  stroke="#1767b7"
                  strokeWidth="1.7"
                  points={points.map((p) => p.join(",")).join(" ")}
                />
                {points.map(([x, y], i) => (
                  <circle key={i} cx={x} cy={y} r="2" fill="#1767b7">
                    <title>
                      {time(items[items.length - 1 - i].At)} ·{" "}
                      {fmt(items[items.length - 1 - i].Value)}
                    </title>
                  </circle>
                ))}
              </svg>
            </td>
            <td>{time(e.At)}</td>
          </tr>
        );
      })}
    </Grid>
  );
}
