import { useMemo, useState } from "react";
import { Outcome } from "../../shared/Outcome";
import { Payload } from "../../shared/Payload";
import { fmt, time, type Row } from "../../shared/types";
import { ReportLine, type Scene } from "../logs/Incidents";
type Detail = Scene;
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

export function Inspector({ detail, span }: { detail: Detail; span?: string }) {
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
