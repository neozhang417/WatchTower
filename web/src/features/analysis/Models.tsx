import { Grid, Stat } from "./Tables";

import { fmt, time, type Row } from "../../shared/types";
type Usage = {
  Model: string;
  Input: number;
  Output: number;
  TTFT: number;
  Millis: number;
  ContextLimit: number;
  InputPrice: number;
  OutputPrice: number;
};
type Props = {
  project: string;
  mode: string;
  from: number;
  to: number;
  clock: number;
  open: (trace: string, span?: string, at?: number) => void;
  change: (mode: string) => void;
};
export function Models({ rows, open }: { rows: Row[]; open: Props["open"] }) {
  const items = rows.map((e) => {
    const u = e.Extra?.Payload as Usage;
    return {
      e,
      u,
      cost: (u.Input * u.InputPrice + u.Output * u.OutputPrice) / 1e6,
    };
  });
  const measured = items.filter((x) => x.u.TTFT > 0);
  const input = items.reduce((n, x) => n + x.u.Input, 0),
    output = items.reduce((n, x) => n + x.u.Output, 0);
  return (
    <>
      <Stat
        values={{
          请求数: items.length,
          "输入 Token": input,
          "输出 Token": output,
          "合计 Token": input + output,
          "平均首字 ms": measured.length
            ? measured.reduce((n, x) => n + x.u.TTFT, 0) / measured.length
            : "—",
          "估算费用 ¥": items.reduce((n, x) => n + x.cost, 0).toFixed(6),
        }}
      />
      <Grid labels="时间|模型|用户|Agent|会话|输入|输出|首字 ms|生成 Token/s|上下文使用率|重试|费用 ¥|链路">
        {items.map(({ e, u, cost }) => (
          <tr key={e.ID}>
            <td>{time(e.At)}</td>
            <td>{u.Model}</td>
            <td>{e.User}</td>
            <td>{e.Agent}</td>
            <td>{e.Extra?.Session}</td>
            <td>{u.Input}</td>
            <td>{u.Output}</td>
            <td>{u.TTFT ? fmt(u.TTFT) : "—"}</td>
            <td>
              {u.TTFT && u.Millis > u.TTFT
                ? fmt((Math.max(0, u.Output - 1) * 1000) / (u.Millis - u.TTFT))
                : "—"}
            </td>
            <td>
              {u.ContextLimit
                ? fmt((100 * (u.Input + u.Output)) / u.ContextLimit) + "%"
                : "—"}
            </td>
            <td>{e.Extra?.Retries || 0}</td>
            <td>{cost.toFixed(6)}</td>
            <td>
              {e.Trace && (
                <button className="link" onClick={() => open(e.Trace, e.Span)}>
                  调用树
                </button>
              )}
            </td>
          </tr>
        ))}
      </Grid>
      <small>按上报的每百万 Token 人民币单价估算，未填单价按 0 计。</small>
    </>
  );
}
