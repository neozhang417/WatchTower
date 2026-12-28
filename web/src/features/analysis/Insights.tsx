import { Payload } from "../../shared/Payload";
import Diagnostics from "./Diagnostics";
import { Models } from "./Models";
import { Rag } from "./Rag";
import { Runtime } from "./Runtime";
import { Grid } from "./Tables";
import { reasons, Tasks, Waits, type Run } from "./Timing";

import { useEffect, useState } from "react";
import { time, type Row } from "../../shared/types";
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
