import type { Row } from "../../shared/types";

type Located = { row: Row; label: string };
type Collection = Map<string, Located>;
const start = (e: Row) => e.Extra?.Started || e.At - e.Value;
const call = (e: Row) => ["in", "out", "function", "agent"].includes(e.Kind);
const phaseLabels: Record<string, string> = {
  input: "输入",
  step: "步骤",
  output: "输出",
};

// Span IDs are execution-specific. Intern semantic paths across BOTH traces,
// including the occurrence among equally named siblings, in start order.
function index(rows: Row[], paths: Map<string, number>) {
  const calls = rows
    .filter(call)
    .sort((a, b) => start(a) - start(b) || a.ID - b.ID);
  const nodes: Collection = new Map(),
    snapshots: Collection = new Map(),
    rag: Collection = new Map(),
    llm: Collection = new Map();
  const children = new Map<string, Row[]>(),
    seen = new Set<Row>();
  const anchors = new Map<string, number>();
  const seq = new Map<string, number>();
  function locate(e: Row, parent: number, name: string) {
    const key = JSON.stringify([parent, e.Service, e.Kind, name]);
    const i = (seq.get(key) || 0) + 1;
    seq.set(key, i);
    const path = key + "/" + i;
    if (!paths.has(path)) paths.set(path, paths.size + 1);
    return { key: String(paths.get(path)), suffix: i > 1 ? " #" + i : "" };
  }
  for (const e of calls) {
    if (!children.has(e.Parent)) children.set(e.Parent, []);
    children.get(e.Parent)!.push(e);
  }
  function visit(e: Row, parent: number, label: string) {
    if (seen.has(e)) return;
    seen.add(e);
    const name = e.Name || e.Function || e.Agent || e.Kind;
    const slot = locate(e, parent, name);
    const parentLabel = label.length > 400 ? "…" + label.slice(-400) : label;
    const title =
      (parentLabel ? parentLabel + " / " : "") +
      e.Service +
      " · " +
      name +
      slot.suffix;
    nodes.set(slot.key, { row: e, label: title });
    if (!e.Span) return;
    anchors.set(e.Span, Number(slot.key));
    for (const child of children.get(e.Span) || [])
      visit(child, Number(slot.key), title);
  }
  for (const e of children.get("") || []) visit(e, 0, "");
  const known = new Set(calls.map((e) => e.Span));
  for (const e of calls) if (!known.has(e.Parent)) visit(e, -1, "父节点缺失");
  for (const e of calls) if (!seen.has(e)) visit(e, -2, "父子关系异常");

  let input = 0,
    output = 0;
  for (const e of rows) {
    const phase = e.Extra?.Phase;
    const dest =
      e.Kind === "rag"
        ? rag
        : e.Kind === "llm"
          ? llm
          : e.Kind === "log" && phase
            ? snapshots
            : null;
    if (!dest) continue;
    const parent = anchors.get(e.Span) ?? 0;
    const name = phase
      ? phaseLabels[phase] + (phase === "step" ? " · " + e.Message : "")
      : e.Name;
    const slot = locate(e, parent, name);
    const where =
      nodes.get(String(parent))?.label ||
      e.Service + " · " + (e.Function || e.Agent || "未关联");
    dest.set(slot.key, { row: e, label: where + " / " + name + slot.suffix });
    if (e.Kind === "llm") {
      const u = e.Extra?.Payload as { Input: number; Output: number };
      input += u.Input ?? 0;
      output += u.Output ?? 0;
    }
  }
  const duration = calls.length
    ? Math.max(...calls.map((e) => start(e) + e.Value)) -
      Math.min(...calls.map(start))
    : null;
  const stats: Record<string, number | null> = {
    "调用跨度 ms": duration,
    调用节点: calls.length,
    失败调用: calls.filter((e) => e.Failed).length,
    重试次数: calls.reduce(
      (n, e) => n + (e.Extra?.Retries || (e.Extra?.Status === "RETRY" ? 1 : 0)),
      0,
    ),
    降级调用: calls.filter((e) => e.Extra?.Status === "DEGRADED").length,
    "RAG 降级": rows.filter(
      (e) => e.Kind === "rag" && e.Extra?.Status === "DEGRADED",
    ).length,
    "输入 Token": llm.size ? input : null,
    "输出 Token": llm.size ? output : null,
    "总 Token": llm.size ? input + output : null,
  };
  return { nodes, snapshots, rag, llm, stats };
}

type Pair = { key: string; label: string; a?: Row; b?: Row };
function pair(a: Collection, b: Collection): Pair[] {
  return Array.from(new Set([...a.keys(), ...b.keys()]), (key) => ({
    key,
    label: (a.get(key) || b.get(key))!.label,
    a: a.get(key)?.row,
    b: b.get(key)?.row,
  }));
}
type Diff = { label: string; path: string; a?: string; b?: string };
function changes(pairs: Pair[]) {
  const diffs: Diff[] = [];
  const limit = 500;
  const composite = (x: unknown): x is Record<string, unknown> =>
    !!x && typeof x === "object";
  function walk(label: string, path: string, a: unknown, b: unknown) {
    if (diffs.length > limit || a === b) return;
    if (composite(a) && composite(b) && Array.isArray(a) === Array.isArray(b)) {
      for (const k of new Set([...Object.keys(a), ...Object.keys(b)])) {
        if (diffs.length > limit) return;
        const key = k.replaceAll("~", "~0").replaceAll("/", "~1");
        walk(
          label,
          path + "/" + key,
          Object.hasOwn(a, k) ? a[k] : undefined,
          Object.hasOwn(b, k) ? b[k] : undefined,
        );
      }
    } else
      diffs.push({
        label,
        path: path || "/",
        a: JSON.stringify(a),
        b: JSON.stringify(b),
      });
  }
  for (const { a, b, label } of pairs)
    walk(label, "", a?.Extra?.Payload, b?.Extra?.Payload);
  return { items: diffs.slice(0, limit), limited: diffs.length > limit };
}
type Doc = {
  ID: string;
  Fused?: number;
  BM25?: number;
  Vector?: number;
  Score?: number;
  Selected?: boolean;
};
type Retrieval = {
  Candidates?: Doc[];
  Decision?: { Source: string; Reason?: string };
};
function documents(e?: Row) {
  const payload = e?.Extra?.Payload as Retrieval | undefined;
  const docs = new Map<string, { id: string; value: string }>();
  const counts = new Map<string, number>();
  for (const [i, d] of (payload?.Candidates || []).entries()) {
    const n = (counts.get(d.ID) || 0) + 1;
    counts.set(d.ID, n);
    docs.set(JSON.stringify([d.ID, n]), {
      id: d.ID + (n === 1 ? "" : " #" + n),
      value: [
        i + 1,
        d.BM25 || "—",
        d.Vector || "—",
        d.Fused || "—",
        d.Score ?? "—",
        d.Selected ? "采用" : "未采用",
      ].join(" / "),
    });
  }
  return {
    docs,
    source: payload?.Decision?.Source,
    reason: payload?.Decision?.Reason,
  };
}
export function compare(a: Row[], b: Row[]) {
  const paths = new Map<string, number>();
  const x = index(a, paths),
    y = index(b, paths);
  const retrievals = pair(x.rag, y.rag).map((p) => {
    const before = documents(p.a),
      after = documents(p.b);
    return {
      ...p,
      before,
      after,
      ids: Array.from(new Set([...before.docs.keys(), ...after.docs.keys()])),
    };
  });
  return {
    stats: Object.keys(x.stats).map((label) => ({
      label,
      a: x.stats[label],
      b: y.stats[label],
    })),
    nodes: pair(x.nodes, y.nodes),
    models: pair(x.llm, y.llm),
    retrievals,
    snapshots: changes(pair(x.snapshots, y.snapshots)),
    snapshotCount: x.snapshots.size + y.snapshots.size,
  };
}
