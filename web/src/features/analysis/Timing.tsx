import { useState, type ReactNode } from "react";
import { stateName } from "../../shared/Outcome";
import { fmt, time, type Row } from "../../shared/types";
import { percent } from "./Decision";

type Open = (trace: string, span?: string, at?: number) => void;
type Step = {
  Stage: string;
  At: number;
  Occurred: number;
  Attempt: string;
  Status: string;
  Business: string;
  Reason: string;
  Trace: string;
  Span: string;
  Service: string;
  HTTPStatus: number;
  Millis: number;
};
export type Run = {
  Task: string;
  Scheduled: number;
  Starts: number;
  Delay: number | null;
  Queue: number | null;
  Callback: number | null;
  Writeback: number | null;
  Business: string;
  State: string;
  Steps: Step[];
};
const stages: Record<string, string> = {
  planned: "登记计划",
  migrated: "任务迁移",
  scanned: "调度扫描",
  queued: "提交执行池",
  started: "开始执行",
  callback: "HTTP 回调",
  writeback: "结果写回",
  finished: "执行结束",
  skipped: "跳过执行",
};
const states: Record<string, string> = {
  duplicate: "重复执行",
  skipped: "已跳过",
  incomplete: "记录不完整",
  missing: "疑似漏执行",
  failed: "含失败阶段",
  finished: "已结束",
  running: "已开始",
  pending: "等待执行",
  unknown: "未见执行计划",
};
const timestamp = (ms: number) =>
  time(ms) + "." + String(ms % 1000).padStart(3, "0");
function Table({ head, children }: { head: string; children: ReactNode }) {
  return (
    <section className="scroll">
      <table>
        <thead>
          <tr>
            {head.split("|").map((x) => (
              <th key={x}>{x}</th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </section>
  );
}
export function Tasks({ rows, open }: { rows: Run[]; open: Open }) {
  const [id, pick] = useState("");
  const [filter, set] = useState("");
  const list = rows.filter(
    (r) =>
      !filter ||
      r.State === filter ||
      (filter === "business" && r.Business === "ERROR"),
  );
  const key = (r: Run) => JSON.stringify([r.Task, r.Scheduled]);
  const run = list.find((r) => key(r) === id) || list[0];
  const failures = new Map<string, Step[]>();
  for (const r of rows)
    for (const s of r.Steps) {
      if (!failures.has(s.Stage)) failures.set(s.Stage, []);
      failures.get(s.Stage)!.push(s);
    }
  return (
    <>
      <div className="line meta">
        <b>计划执行 {rows.length} 次</b>重复执行{" "}
        {rows.filter((r) => r.State === "duplicate").length} · 疑似漏执行{" "}
        {rows.filter((r) => r.State === "missing").length} · 业务失败{" "}
        {rows.filter((r) => r.Business === "ERROR").length}
        <select
          aria-label="任务状态"
          value={filter}
          onChange={(e) => set(e.target.value)}
        >
          <option value="">全部任务状态</option>
          {Object.entries({ ...states, business: "业务失败" }).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </select>
      </div>
      <div className="line meta">
        <b>阶段失败率</b>
        {Array.from(failures, ([key, steps]) => (
          <span key={key}>
            {stages[key]}{" "}
            {percent(
              steps.filter((s) => ["ERROR", "TIMEOUT"].includes(s.Status))
                .length,
              steps.length,
            )}
          </span>
        ))}
      </div>
      <p>
        按计划时间查询。耗时单位为毫秒，重复执行时展示首次执行耗时。仅已登记计划且超过宽限期的记录会标为疑似漏执行。
      </p>
      <Table head="任务 ID|计划时间|执行次数|调度延迟|排队|回调|写回|状态|业务结果">
        {list.map((r) => (
          <tr key={key(r)} className={run === r ? "active" : ""}>
            <td>
              <button className="link" onClick={() => pick(key(r))}>
                {r.Task}
              </button>
            </td>
            <td>{timestamp(r.Scheduled)}</td>
            <td>{r.Starts}</td>
            {[r.Delay, r.Queue, r.Callback, r.Writeback].map((n, i) => (
              <td key={i}>{fmt(n)}</td>
            ))}
            <td
              className={
                ["duplicate", "missing", "failed"].includes(r.State)
                  ? "danger"
                  : ""
              }
            >
              {states[r.State]}
            </td>
            <td className={r.Business === "ERROR" ? "danger" : ""}>
              {r.Business === "MIXED" ? "结果不一致" : stateName(r.Business)}
            </td>
          </tr>
        ))}
      </Table>
      {!run ? (
        <p>暂无匹配记录</p>
      ) : (
        <>
          <h3>
            {run.Task} · {timestamp(run.Scheduled)}
          </h3>
          <Table head="发生时间|阶段|尝试 ID|服务|耗时 ms|执行状态|业务结果|HTTP|原因|链路">
            {run.Steps.map((s, i) => (
              <tr key={i}>
                <td>{timestamp(s.Occurred)}</td>
                <td>{stages[s.Stage]}</td>
                <td>{s.Attempt || "—"}</td>
                <td>{s.Service}</td>
                <td>{fmt(s.Millis)}</td>
                <td
                  className={
                    ["ERROR", "TIMEOUT"].includes(s.Status) ? "danger" : ""
                  }
                >
                  {stateName(s.Status)}
                </td>
                <td>{stateName(s.Business)}</td>
                <td>{s.HTTPStatus || "—"}</td>
                <td>{s.Reason || "—"}</td>
                <td>
                  {s.Trace && (
                    <button
                      className="link"
                      onClick={() => open(s.Trace, s.Span, s.At)}
                    >
                      调用树
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </Table>
        </>
      )}
    </>
  );
}
type Wait = {
  ModelStart?: number;
  FirstContent?: number;
  FirstPush?: number;
  Visible?: number;
  Thinking?: number;
};
export const reasons: Record<string, string> = {
  visible: "已显示",
  pushed: "已推送，未确认显示",
  quit: "主动退出",
  disconnected: "连接断开",
  timeout: "超时",
  error: "服务异常",
};
function diff(end?: number, start?: number) {
  return end == null || start == null ? null : end - start;
}
export function Waits({ rows, open }: { rows: Row[]; open: Open }) {
  const items = rows.map((r) => ({ r, x: r.Extra!.Payload as Wait }));
  const seen = items
    .flatMap(({ x }) => (x.Visible == null ? [] : [x.Visible]))
    .sort((a, b) => a - b);
  return (
    <>
      <div className="line meta">
        <b>
          浏览器确认 {seen.length} / {rows.length}
        </b>
        平均等待{" "}
        {fmt(
          seen.length ? seen.reduce((a, b) => a + b, 0) / seen.length : null,
        )}{" "}
        ms · P95 {fmt(seen[Math.ceil(seen.length * 0.95) - 1])} ms · 主动退出{" "}
        {rows.filter((r) => r.Name === "quit").length} · 连接断开{" "}
        {rows.filter((r) => r.Name === "disconnected").length}
      </div>
      <p>
        用户等待从提交到浏览器首次显示。服务端分段从收到回答开始，思考时间单列。单位为毫秒，未上报的阶段留空。
      </p>
      <Table head="时间|会话|轮次|用户思考|Agent 处理|模型首字|首字至推送|服务端总计|用户等待|结果|链路">
        {items.map(({ r, x }) => (
          <tr key={r.ID}>
            <td>{time(r.At)}</td>
            <td>{r.Extra?.Session}</td>
            <td>{r.Extra?.Round}</td>
            {[
              x.Thinking,
              x.ModelStart,
              diff(x.FirstContent, x.ModelStart),
              diff(x.FirstPush, x.FirstContent),
              x.FirstPush,
              x.Visible,
            ].map((n, i) => (
              <td key={i}>{fmt(n ?? null)}</td>
            ))}
            <td className={r.Failed ? "danger" : ""}>{reasons[r.Name]}</td>
            <td>
              {r.Trace && (
                <button className="link" onClick={() => open(r.Trace, r.Span)}>
                  调用树
                </button>
              )}
            </td>
          </tr>
        ))}
      </Table>
    </>
  );
}
