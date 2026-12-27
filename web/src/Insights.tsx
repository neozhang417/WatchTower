import {
  type Decision,
  DecisionDetail,
  DecisionStats,
  source,
  percent,
} from "./Decision";
import { Tasks, Waits, type Run, reasons } from "./Timing";
import Diagnostics from "./Diagnostics";
import { Payload } from "./AgentDebug";
import { useEffect, useState, type ReactNode } from "react";
import { fmt, time, type Row } from "./types";
type Turn = {
  Session: string;
  Trace: string;
  Round: number;
  Count: number;
  Failed: boolean;
  Degraded: boolean;
  BusinessFailed: boolean;
  Start: number;
  End: number;
};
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
type Doc = {
  ID: string;
  BM25: number;
  Vector: number;
  Fused: number;
  Score: number;
  Selected: boolean;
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
export const sections: Record<string, string> = {
  sessions: "会话回放",
  rag: "RAG 检索",
  llm: "模型用量",
  runtime: "运行时",
  wait: "用户等待",
  task: "任务执行",
};
function Grid({ labels, children }: { labels: string; children: ReactNode }) {
  return (
    <section className="scroll">
      <table>
        <thead>
          <tr>
            {labels.split("|").map((s) => (
              <th key={s}>{s}</th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </section>
  );
}
function Stat({ values }: { values: Record<string, string | number> }) {
  return (
    <section className="metrics">
      {Object.entries(values).map(([k, v]) => (
        <div key={k}>
          <small>{k}</small>
          <b>{typeof v === "string" ? v : fmt(v)}</b>
        </div>
      ))}
    </section>
  );
}
function Runtime({ rows }: { rows: Row[] }) {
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
function Rag({ rows, open }: { rows: Row[]; open: Props["open"] }) {
  const [id, pick] = useState(0);
  const entries = rows.map((e) => ({
    e,
    decision: (e.Extra?.Payload as { Decision?: Decision }).Decision,
    docs: (e.Extra?.Payload as { Candidates: Doc[] }).Candidates || [],
  }));
  const items = entries.filter((x) => x.decision?.Source !== "bypass");
  const chosen = entries.find((x) => x.e.ID === id) || entries[0];
  const count = items.reduce((n, x) => n + x.docs.length, 0);
  const duplicates = items.reduce(
    (n, x) => n + x.docs.length - new Set(x.docs.map((d) => d.ID)).size,
    0,
  );
  const methods = new Map<
    string,
    { n: number; ms: number; hits: number; empty: number }
  >();
  for (const { e, docs } of items) {
    const stats = methods.get(e.Name) || { n: 0, ms: 0, hits: 0, empty: 0 };
    stats.n++;
    stats.ms += e.Value;
    stats.hits += docs.length;
    if (!docs.length) stats.empty++;
    methods.set(e.Name, stats);
  }
  const scores = [0, 0, 0, 0];
  for (const x of items)
    for (const d of x.docs)
      scores[d.Score < 0.5 ? 0 : d.Score < 0.75 ? 1 : d.Score < 0.9 ? 2 : 3]++;
  return (
    <>
      <Stat
        values={{
          检索次数: items.length,
          零命中率: percent(
            items.filter((x) => !x.docs.length).length,
            items.length,
          ),
          平均召回: fmt(items.length ? count / items.length : null),
          文档重复率: count ? fmt((100 * duplicates) / count) + "%" : "—",
          "平均耗时 ms": fmt(
            items.length
              ? items.reduce((n, x) => n + x.e.Value, 0) / items.length
              : null,
          ),
        }}
      />
      <DecisionStats
        decisions={entries.flatMap((x) => (x.decision ? [x.decision] : []))}
      />
      <Grid labels="检索方式|检索次数|平均耗时 ms|平均召回|零命中">
        {Array.from(methods, ([k, x]) => (
          <tr key={k}>
            <td>{k}</td>
            <td>{x.n}</td>
            <td>{fmt(x.ms / x.n)}</td>
            <td>{fmt(x.hits / x.n)}</td>
            <td>{x.empty}</td>
          </tr>
        ))}
      </Grid>
      <div className="line meta">
        相似度分布{" "}
        {["< 0.5", "0.5 – 0.75", "0.75 – 0.9", "≥ 0.9"].map((s, i) => (
          <span key={s}>
            {s}　<b>{scores[i]}</b>
          </span>
        ))}
      </div>
      <div className="split-data">
        <Grid labels="时间|检索方式|耗时 ms|召回|决策">
          <>
            {entries.map(({ e, docs, decision }) => (
              <tr key={e.ID} className={e === chosen.e ? "active" : ""}>
                <td>
                  <button className="link" onClick={() => pick(e.ID)}>
                    {time(e.At)}
                  </button>
                </td>
                <td>{e.Name}</td>
                <td>{fmt(e.Value)}</td>
                <td>{docs.length}</td>
                <td className={e.Extra?.Status === "DEGRADED" ? "warn" : ""}>
                  {source(decision)}{" "}
                  {e.Extra?.Status === "DEGRADED" ? "· 降级" : ""}
                </td>
              </tr>
            ))}
          </>
        </Grid>
        <div>
          <div className="line meta">
            <b>{chosen.e.Name}</b>
            {chosen.e.Trace && (
              <button
                className="link"
                onClick={() => open(chosen.e.Trace, chosen.e.Span)}
              >
                查看调用树
              </button>
            )}
          </div>
          <DecisionDetail value={chosen.decision} />
          {chosen.docs.length ? (
            <Grid labels="文档 ID|BM25|向量|融合|相似度|采用">
              {chosen.docs.map((d, i) => (
                <tr key={i}>
                  <td>{d.ID}</td>
                  <td>{d.BM25 || "—"}</td>
                  <td>{d.Vector || "—"}</td>
                  <td>{d.Fused || "—"}</td>
                  <td>{d.Score}</td>
                  <td>{d.Selected ? "是" : "否"}</td>
                </tr>
              ))}
            </Grid>
          ) : chosen.decision?.Source === "bypass" ? null : (
            <section className="empty">本次检索未召回文档</section>
          )}
        </div>
      </div>
    </>
  );
}
function Models({ rows, open }: { rows: Row[]; open: Props["open"] }) {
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
export default function Insights({
  project,
  mode,
  from,
  to,
  clock,
  open,
  change,
}: Props) {
  const [filter, apply] = useState<Record<string, string>>({});
  const [data, set] = useState<{
    rows: Row[] | Turn[] | Run[];
    truncated: boolean;
  }>();
  const [error, fail] = useState(false);
  useEffect(() => {
    const ctl = new AbortController();
    const q = new URLSearchParams({
      ...filter,
      project,
      kind: mode,
      from: String(from),
      to: String(to),
    });
    fetch("/api/analysis?" + q, { signal: ctl.signal })
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((v) => {
        if (!ctl.signal.aborted) {
          set(v);
          fail(false);
        }
      })
      .catch(() => {
        if (!ctl.signal.aborted) fail(true);
      });
    return () => ctl.abort();
  }, [project, mode, from, to, clock, filter]);
  const rows = data?.rows as Row[] | undefined;
  return (
    <>
      <section className="filters">
        <form
          className="line"
          onSubmit={(e) => {
            e.preventDefault();
            set(undefined);
            apply(
              Object.fromEntries(new FormData(e.currentTarget)) as Record<
                string,
                string
              >,
            );
          }}
        >
          {mode === "task" && (
            <button type="button" onClick={() => change("metric")}>
              ← 业务指标
            </button>
          )}
          {mode !== "runtime" && mode !== "task" && (
            <select
              aria-label="分析类型"
              value={mode}
              onChange={(e) => change(e.target.value)}
            >
              {Object.entries(sections)
                .filter(([k]) => k !== "runtime" && k !== "task")
                .map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
            </select>
          )}
          {Object.entries(
            mode === "task"
              ? { task: "任务 ID" }
              : mode === "runtime"
                ? { service: "服务", name: "指标名" }
                : {
                    session: "会话 ID",
                    user: "用户 ID",
                    agent: "Agent",
                    ...(mode === "wait"
                      ? { name: "等待结果" }
                      : mode !== "sessions"
                        ? { name: mode === "rag" ? "检索方式" : "模型" }
                        : {}),
                  },
          ).map(([k, v]) =>
            mode === "wait" && k === "name" ? (
              <select key={k} name={k} aria-label="等待结果">
                <option value="">全部等待结果</option>
                {Object.entries(reasons).map(([code, label]) => (
                  <option key={code} value={code}>
                    {label}
                  </option>
                ))}
              </select>
            ) : (
              <input key={k} name={k} aria-label={v} placeholder={v} />
            ),
          )}
          <button>查询</button>
          <button type="reset" onClick={() => apply({})}>
            清空
          </button>
        </form>
      </section>
      <div className="line meta">
        <b>
          {project} / {sections[mode]}
        </b>
        {time(from)} 至 {time(to)}
        {mode === "runtime" && (
          <small>
            选择 WatchTower 查看平台自身指标。其他服务通过 SDK 上报。
          </small>
        )}
      </div>
      {mode === "runtime" && <Diagnostics project={project} clock={clock} />}
      {data?.truncated && (
        <p className="warn">
          达到查询上限，统计仅覆盖最近 {rows?.length} 条，请缩小时间范围。
        </p>
      )}
      {error ? (
        <p role="alert">查询失败</p>
      ) : !rows ? (
        <p>查询中…</p>
      ) : !rows.length ? (
        <section className="empty">当前范围暂无记录</section>
      ) : mode === "task" ? (
        <Tasks rows={data!.rows as Run[]} open={open} />
      ) : mode === "wait" ? (
        <Waits rows={rows} open={open} />
      ) : mode === "runtime" ? (
        <Runtime rows={rows} />
      ) : mode === "rag" ? (
        <Rag rows={rows} open={open} />
      ) : mode === "llm" ? (
        <Models rows={rows} open={open} />
      ) : (
        <Sessions
          turns={data!.rows as Turn[]}
          project={project}
          from={from}
          to={to}
          open={open}
        />
      )}
    </>
  );
}

function Sessions({
  turns,
  project,
  from,
  to,
  open,
}: {
  turns: Turn[];
  project: string;
  from: number;
  to: number;
  open: Props["open"];
}) {
  const [focus, pick] = useState<Turn>();
  const [events, set] = useState<Row[]>();
  const [hint, msg] = useState("");
  const ordered = turns
    .slice()
    .sort(
      (a, b) =>
        a.Session.localeCompare(b.Session) ||
        a.Round - b.Round ||
        a.Start - b.Start,
    );
  const group = ordered.filter((x) => x.Session === focus?.Session);
  const i = group.findIndex(
    (x) => x.Round === focus?.Round && x.Trace === focus?.Trace,
  );
  useEffect(() => {
    if (!focus) return;
    const ctl = new AbortController();
    set(undefined);
    msg("");
    const q = new URLSearchParams({
      project,
      trace: focus.Trace,
      from: String(from),
      to: String(to),
    });
    fetch("/api/traces?" + q, { signal: ctl.signal })
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((d: { rows: Row[]; truncated: boolean }) => {
        if (ctl.signal.aborted) return;
        set(
          d.rows.filter(
            (e) =>
              e.Extra?.Session === focus.Session &&
              (e.Extra.Round || 0) === focus.Round,
          ),
        );
        if (d.truncated) msg("本轮记录达到链路展示上限");
      })
      .catch(() => {
        if (!ctl.signal.aborted) msg("加载失败");
      });
    return () => ctl.abort();
  }, [focus, project, from, to]);
  return (
    <>
      {focus && (
        <section className="filters">
          <div className="line">
            <b>
              {focus.Session} · 第 {focus.Round} 轮
            </b>
            <button disabled={i <= 0} onClick={() => pick(group[i - 1])}>
              上一轮
            </button>
            <button
              disabled={i < 0 || i >= group.length - 1}
              onClick={() => pick(group[i + 1])}
            >
              下一轮
            </button>
            <button onClick={() => pick(undefined)}>关闭回放</button>
            <small>{hint}</small>
          </div>
          <div className="scroll">
            {events?.map((e) => (
              <article key={e.ID} className="turn">
                <small>
                  {time(e.At)} · {e.Agent || e.Service} / {e.Function || e.Kind}
                </small>
                <b className={e.Failed ? "danger" : ""}>
                  {" "}
                  {e.Extra?.Phase || e.Level} {e.Name}
                </b>
                <pre>{e.Message}</pre>
                <Payload row={e} />
              </article>
            ))}
          </div>
        </section>
      )}
      <Grid labels="会话|轮次|首条记录|末条记录|事件数|状态|回放|调用树">
        {ordered.map((x) => (
          <tr key={JSON.stringify([x.Session, x.Round, x.Trace])}>
            <td>{x.Session}</td>
            <td>{x.Round}</td>
            <td>{time(x.Start)}</td>
            <td>{time(x.End)}</td>
            <td>{x.Count}</td>
            <td>
              {[
                x.Failed && "含错误",
                x.Degraded && "含降级",
                x.BusinessFailed && "业务失败",
              ]
                .filter(Boolean)
                .join(" · ") || "正常"}
            </td>
            <td>
              <button onClick={() => pick(x)}>回放本轮</button>
            </td>
            <td>
              <button className="link" onClick={() => open(x.Trace)}>
                {x.Trace}
              </button>
            </td>
          </tr>
        ))}
      </Grid>
    </>
  );
}
