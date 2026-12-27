import { useEffect, useMemo, useState } from "react";
import Compare from "./Compare";
import { Download, ReportLine, sceneURL, type Scene } from "./Incidents";
import { Outcome, OutcomeFilters } from "./Outcome";
import { fmt, time, type Row } from "./types";

type Target = { User: string; Agent: string; Function: string };
type Grant = Target & { ID: string; Service: string; Expires: number };
type ListItem = {
  Trace: string;
  At: number;
  Failed: boolean;
  Degraded: boolean;
  BusinessFailed: boolean;
};
type Detail = Scene;
const fields = { User: "用户 ID", Agent: "Agent", Function: "函数" };
const phases: Record<string, string> = {
  input: "输入",
  step: "中间结果",
  output: "输出",
};
const kinds: Record<string, string> = {
  in: "入口",
  out: "主调",
  agent: "Agent",
  function: "函数",
  log: "日志",
  rag: "检索",
  llm: "模型",
  task: "任务",
  metric: "指标",
  resource: "资源",
  heartbeat: "心跳",
  wait: "等待",
};
async function api<T>(url: string, opts?: RequestInit): Promise<T> {
  const r = await fetch(url, opts);
  if (!r.ok) throw Error();
  return r.json();
}
function Grants({ project }: { project: string }) {
  const [rules, set] = useState<Grant[]>([]);
  const [services, options] = useState<string[]>([]);
  const [error, fail] = useState("");
  const [busy, wait] = useState(false);
  const [version, refresh] = useState(0);
  const base = "/api/debug?" + new URLSearchParams({ project });
  useEffect(() => {
    let active = true;
    const load = () =>
      api<Grant[]>(base)
        .then((x) => {
          if (active) set(x);
        })
        .catch(() => {
          if (active) fail("读取规则失败");
        });
    load();
    const timer = setInterval(load, 5000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [base, version]);
  useEffect(() => {
    api<string[]>("/api/services?" + new URLSearchParams({ project }))
      .then(options)
      .catch(() => fail("读取服务列表失败"));
  }, [project]);
  async function update(service: string, id: string, body?: object) {
    wait(true);
    fail("");
    try {
      await api(base + "&" + new URLSearchParams({ service, id }), {
        method: id ? "DELETE" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body || {}),
      });
      refresh((n) => n + 1);
    } catch {
      fail("更新失败，请检查目标、期限或规则数量。");
    } finally {
      wait(false);
    }
  }
  return (
    <section className="filters debug-rules">
      <details>
        <summary>动态 DEBUG · {rules.length} 条生效规则</summary>
        <p>
          同一规则中的条件须全部匹配。SDK 每 3
          秒同步，仅调整平台上报。规则到期或服务端重启后失效。
        </p>
        <form
          className="line"
          onSubmit={(e) => {
            e.preventDefault();
            const d = Object.fromEntries(new FormData(e.currentTarget));
            if (![d.User, d.Agent, d.Function].some((v) => String(v).trim())) {
              fail("请至少填写用户 ID、Agent 或函数中的一项");
              return;
            }
            update(String(d.service), "", { ...d, Minutes: Number(d.Minutes) });
          }}
        >
          <select required aria-label="调试服务" name="service">
            {services.map((s) => (
              <option key={s}>{s}</option>
            ))}
          </select>
          {Object.entries(fields).map(([k, v]) => (
            <input
              key={k}
              name={k}
              aria-label={"调试" + v}
              placeholder={v}
              maxLength={256}
            />
          ))}
          <select name="Minutes" aria-label="调试时长">
            {[5, 15, 30, 60].map((n) => (
              <option key={n} value={n}>
                {n} 分钟
              </option>
            ))}
          </select>
          <button disabled={busy || !services.length}>开启 DEBUG</button>
        </form>
        {rules.map((x) => (
          <div className="line grant" key={x.ID}>
            <b>{x.Service}</b>
            {Object.entries(fields).map(
              ([k, v]) =>
                x[k as keyof Target] && (
                  <span key={k}>
                    {v} · {x[k as keyof Target]}
                  </span>
                ),
            )}
            <small>{time(x.Expires)} 到期</small>
            <button
              className="link"
              disabled={busy}
              onClick={() => update(x.Service, x.ID)}
            >
              停止调试
            </button>
          </div>
        ))}
      </details>
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

type Node = {
  key: string;
  row: Row;
  logs: Row[];
  depth: number;
  missing: boolean;
};
function tree(rows: Row[]) {
  const nodes = new Map<string, Node>();
  for (const row of rows) {
    const key = row.Span || "";
    let node = nodes.get(key);
    if (!node) {
      node = { key, row, logs: [], depth: 0, missing: false };
      nodes.set(key, node);
    }
    if (
      [
        "log",
        "rag",
        "llm",
        "wait",
        "task",
        "metric",
        "resource",
        "heartbeat",
      ].includes(row.Kind)
    )
      node.logs.push(row);
    else node.row = row;
  }
  const children = new Map<string, Node[]>(),
    roots: Node[] = [];
  for (const node of nodes.values()) {
    const parent = node.row.Parent;
    if (!parent || !nodes.has(parent) || parent === node.key) {
      node.missing = !!parent;
      roots.push(node);
    } else {
      const list = children.get(parent) || [];
      list.push(node);
      children.set(parent, list);
    }
  }
  const out: Node[] = [],
    seen = new Set<string>();
  function visit(node: Node, depth: number) {
    if (seen.has(node.key)) return;
    seen.add(node.key);
    node.depth = depth;
    out.push(node);
    for (const child of children.get(node.key) || []) visit(child, depth + 1);
  }
  for (const root of roots) visit(root, 0);
  for (const node of nodes.values())
    if (!seen.has(node.key)) {
      node.missing = true;
      visit(node, 0);
    }
  return out;
}

export function Payload({ row }: { row: Row }) {
  const extra = row.Extra;
  if (!extra || !("Payload" in extra)) return null;
  return (
    <pre className="payload">{JSON.stringify(extra.Payload, null, 2)}</pre>
  );
}

function Waterfall({
  nodes,
  select,
}: {
  nodes: Node[];
  select: (s: string) => void;
}) {
  const spans = nodes
    .filter((n) => ["in", "out", "function", "agent"].includes(n.row.Kind))
    .map((n) => {
      const start = n.row.Extra?.Started || n.row.At - n.row.Value;
      return { ...n, start, end: start + n.row.Value };
    });
  if (!spans.length) return null;
  const min = Math.min(...spans.map((s) => s.start)),
    max = Math.max(...spans.map((s) => s.end)),
    range = Math.max(1, max - min);
  const slow = Math.max(...spans.map((s) => s.row.Value));
  return (
    <section className="scroll waterfall">
      <h3>
        时间瀑布{" "}
        <small>
          0 — {fmt(max - min)} ms · 蓝色为调用，橙色为最慢，红色为失败 · 耗时 /
          自身耗时
        </small>
      </h3>
      {spans.map((s) => {
        const children = spans
          .filter((c) => c.row.Parent === s.key && s.key && s.key !== c.key)
          .sort((a, b) => a.start - b.start);
        let cursor = s.start,
          covered = 0;
        for (const c of children) {
          covered += Math.max(
            0,
            Math.min(c.end, s.end) - Math.max(cursor, c.start),
          );
          cursor = Math.max(cursor, c.end);
        }
        const own = Math.max(0, s.row.Value - covered);
        return (
          <button
            key={s.key}
            onClick={() => select(s.key)}
            title={time(s.start) + " · 起点 +" + fmt(s.start - min) + " ms"}
          >
            <span style={{ paddingLeft: s.depth * 12 }}>
              {s.row.Name || s.key}
            </span>
            <i>
              <b
                style={{
                  left: (100 * (s.start - min)) / range + "%",
                  width: (100 * s.row.Value) / range + "%",
                  background: s.row.Failed
                    ? "#ba392a"
                    : s.row.Value === slow
                      ? "#b97916"
                      : "#3a7fc0",
                }}
              />
            </i>
            <span>
              {fmt(s.row.Value)} / {fmt(own)} ms
            </span>
          </button>
        );
      })}
    </section>
  );
}

function Inspector({ detail, span }: { detail: Detail; span?: string }) {
  const nodes = useMemo(() => tree(detail.rows), [detail]);
  const [selected, pick] = useState<string | undefined>(span);
  const [phase, show] = useState("");
  const current = nodes.find((x) => x.key === selected) || nodes[0];
  if (!current)
    return <section className="empty">当前时段没有该 Trace 的记录。</section>;
  const r = current.row;
  return (
    <>
      {detail.report && <ReportLine report={detail.report} />}
      {detail.truncated && !detail.report && (
        <p className="warn">
          数据达到展示上限，调用树可能不完整。请缩小时间范围。
        </p>
      )}
      <Waterfall
        nodes={nodes}
        select={(k) => {
          pick(k);
          show("");
        }}
      />
      <section className="trace-grid">
        <div>
          <h3>
            调用树 <small>{nodes.length} 个节点</small>
          </h3>
          {nodes.map((n) => {
            const e = n.row;
            return (
              <button
                key={n.key}
                className="trace-node"
                aria-pressed={current === n}
                style={{ paddingLeft: 14 + Math.min(n.depth, 12) * 17 }}
                onClick={() => {
                  pick(n.key);
                  show("");
                }}
              >
                <small>
                  {n.depth > 0 ? "└ " : ""}
                  {kinds[e.Kind]}
                </small>
                <span
                  className={e.Failed || e.Level === "ERROR" ? "danger" : ""}
                >
                  {n.key
                    ? e.Name || e.Function || e.Agent || n.key
                    : "未关联 Span"}{" "}
                  {e.Extra?.Status && <Outcome row={e} />}{" "}
                  {n.logs.some((l) => l.Extra?.Status === "DEGRADED") &&
                    e.Extra?.Status !== "DEGRADED" && (
                      <small className="warn">含降级</small>
                    )}
                </span>
                <small>
                  {e.Kind === "log"
                    ? n.logs.length + " 条"
                    : fmt(e.Value) + " ms"}
                </small>
              </button>
            );
          })}
        </div>
        <div className="node-detail" key={current.key}>
          <h3>
            {r.Name || r.Function || r.Agent || "节点详情"}{" "}
            <small>
              {r.Service} · {time(r.At)}
            </small>
          </h3>
          <small>
            Span {r.Span || "—"} · 父 Span {r.Parent || "—"} · 用户{" "}
            {r.User || "—"}
          </small>
          {current.missing && (
            <p className="warn">父节点缺失或关系异常，已单独展示。</p>
          )}
          {r.Kind === "log" && (
            <p className="warn">仅收到日志，未找到调用事件。</p>
          )}
          {(r.Extra?.Status || r.Failed || r.Extra?.Business) && (
            <p>
              执行 <Outcome row={r} /> {r.Extra?.Reason}
            </p>
          )}
          {r.Kind !== "log" && <Payload row={r} />}
          {!current.logs.length && <p>该节点没有关联日志或调试快照。</p>}
          {current.logs.length > 0 && (
            <div className="line" style={{ marginTop: 12 }}>
              <select
                aria-label="节点记录类型"
                value={phase}
                onChange={(ev) => show(ev.target.value)}
              >
                <option value="">全部记录（{current.logs.length}）</option>
                {Object.entries({ ...phases, log: "普通日志" }).map(
                  ([k, v]) => (
                    <option key={k} value={k}>
                      {v}（
                      {
                        current.logs.filter(
                          (e) => (e.Extra?.Phase || "log") === k,
                        ).length
                      }
                      ）
                    </option>
                  ),
                )}
              </select>
            </div>
          )}
          {current.logs
            .filter((log) => !phase || (log.Extra?.Phase || "log") === phase)
            .map((log) => (
              <article key={log.ID}>
                <div className="line">
                  <b>
                    {phases[log.Extra?.Phase || ""] || log.Level || log.Kind}
                  </b>
                  <small>
                    {time(log.At).slice(11)}.
                    {String(log.At % 1000).padStart(3, "0")}
                  </small>
                </div>
                {log.Kind !== "log" && (
                  <span>
                    {log.Name} · {fmt(log.Value)}
                  </span>
                )}
                {log.Message !== phases[log.Extra?.Phase || ""] && (
                  <pre>{log.Message}</pre>
                )}
                <Payload row={log} />
              </article>
            ))}
        </div>
      </section>
    </>
  );
}

type Props = {
  project: string;
  from: number;
  to: number;
  clock: number;
  trace: string;
  span?: string;
  full: boolean;
  choose: (id: string, full?: boolean) => void;
  back?: () => void;
};
export default function AgentDebug({
  project,
  from,
  to,
  clock,
  trace,
  span,
  choose,
  full,
  back,
}: Props) {
  const [ids, pair] = useState<[string, string]>();
  const [filters, apply] = useState<Record<string, string>>({});
  const [list, set] = useState<ListItem[]>([]);
  const [data, load] = useState<Detail>();
  const [error, fail] = useState(false);
  useEffect(() => {
    const ctl = new AbortController();
    const params = new URLSearchParams({
      ...filters,
      project,
      from: String(from),
      to: String(to),
      trace,
    });
    fail(false);
    api<Detail | ListItem[]>(
      trace && full ? sceneURL(project, trace) : "/api/traces?" + params,
      { signal: ctl.signal },
    )
      .then((x) => {
        if (!ctl.signal.aborted) {
          if (Array.isArray(x)) set(x);
          else load(x);
        }
      })
      .catch(() => {
        if (!ctl.signal.aborted) fail(true);
      });
    return () => ctl.abort();
  }, [project, from, to, clock, trace, filters, full]);
  return (
    <>
      <Grants project={project} />
      <section className="filters">
        <form
          className="line"
          key={trace}
          onSubmit={(e) => {
            e.preventDefault();
            const d = Object.fromEntries(
              new FormData(e.currentTarget),
            ) as Record<string, string>;
            const id = d.trace.trim();
            delete d.trace;
            apply(d);
            load(undefined);
            set([]);
            choose(id);
          }}
        >
          {back && (
            <button type="button" onClick={back}>
              ← 返回
            </button>
          )}
          {trace && (
            <button
              type="button"
              onClick={() => {
                load(undefined);
                choose("");
              }}
            >
              链路列表
            </button>
          )}
          <input
            name="trace"
            aria-label="查询 Trace ID"
            placeholder="Trace ID"
            defaultValue={trace}
          />
          {!trace &&
            Object.entries({
              user: "用户 ID",
              agent: "Agent",
              func: "函数",
            }).map(([k, v]) => (
              <input
                name={k}
                key={k}
                aria-label={"查找" + v}
                placeholder={v}
                defaultValue={filters[k]}
              />
            ))}
          {!trace && <OutcomeFilters filters={filters} />}
          <button>查询链路</button>
          {!ids && (
            <button type="button" onClick={() => pair([trace, ""])}>
              对比 Trace
            </button>
          )}
          {trace && (
            <>
              <button
                type="button"
                onClick={() => {
                  load(undefined);
                  choose(trace, !full);
                }}
              >
                {full ? "回到所选时段" : "查看完整现场"}
              </button>
              <Download project={project} trace={trace} />
            </>
          )}
        </form>
      </section>
      <div className="line meta">
        <b>{trace ? "Trace · " + trace : "最近 50 条链路"}</b>
        {full && trace ? "全部已保留记录" : time(from) + " 至 " + time(to)}
        {trace && <small>查看链路时暂停自动刷新</small>}
      </div>
      {ids && (
        <Compare
          project={project}
          ids={ids}
          submit={pair}
          close={() => pair(undefined)}
        />
      )}
      {error ? (
        <p role="alert">链路查询失败，请检查时间范围或服务。</p>
      ) : trace ? (
        data ? (
          <Inspector detail={data} span={span} />
        ) : (
          <p>查询中…</p>
        )
      ) : (
        <section className="scroll">
          {list.length ? (
            <table>
              <thead>
                <tr>
                  <th>最近事件</th>
                  <th>Trace ID</th>
                  <th>匹配记录</th>
                  <th>对比</th>
                </tr>
              </thead>
              <tbody>
                {list.map((item) => (
                  <tr key={item.Trace}>
                    <td>{time(item.At)}</td>
                    <td>
                      <button
                        className="link"
                        onClick={() => {
                          load(undefined);
                          choose(item.Trace);
                        }}
                      >
                        {item.Trace}
                      </button>
                    </td>
                    <td>
                      {[
                        item.Failed && "含错误",
                        item.Degraded && "含降级",
                        item.BusinessFailed && "业务失败",
                      ]
                        .filter(Boolean)
                        .join(" · ") || "未发现错误"}
                    </td>
                    <td>
                      <button
                        className="link"
                        onClick={() =>
                          pair(
                            ids?.[0] && ids[0] !== item.Trace
                              ? [ids[0], item.Trace]
                              : [item.Trace, ""],
                          )
                        }
                      >
                        {!ids?.[0]
                          ? "设为基准"
                          : item.Trace === ids[0]
                            ? "基准 A"
                            : "与基准对比"}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <div className="empty">
              当前范围内暂无链路。可按 Trace ID 查询，或展开动态 DEBUG
              配置采集。
            </div>
          )}
        </section>
      )}
    </>
  );
}
