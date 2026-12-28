import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Outcome } from "../../shared/Outcome";
import { fmt, type Row } from "../../shared/types";
import { Download, ReportLine, sceneURL, type Scene } from "../logs/Incidents";
import { compare } from "./traceDiff";

type IDs = [string, string];
function grid(head: string, body: ReactNode) {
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
        <tbody>{body}</tbody>
      </table>
    </section>
  );
}
function delta(a: number | null, b: number | null) {
  if (a == null || b == null) return "—";
  const d = b - a;
  return (
    (d > 0 ? "+" : "") +
    fmt(d) +
    (a !== 0 && d !== 0
      ? " (" + (d > 0 ? "+" : "") + fmt((100 * d) / a) + "%)"
      : "")
  );
}
function result(e?: Row) {
  return e ? (
    <>
      <Outcome row={e} /> {e.Extra?.Retries ? " · 重试 " + e.Extra.Retries : ""}{" "}
      {e.Extra?.Reason}
    </>
  ) : (
    "—"
  );
}
function model(e?: Row) {
  if (!e) return "—";
  const u = e.Extra?.Payload as { Input: number; Output: number };
  return fmt(u.Input ?? 0) + " / " + fmt(u.Output ?? 0);
}
function source(x: { source?: string; reason?: string }) {
  return (
    (x.source === "document"
      ? "题库原题"
      : x.source === "fallback"
        ? "LLM 兜底"
        : x.source === "bypass"
          ? "主动跳过"
          : "—") + (x.reason ? " · " + x.reason : "")
  );
}

function Results({
  scenes,
  ids,
  project,
}: {
  scenes: Scene[];
  ids: IDs;
  project: string;
}) {
  const data = useMemo(() => compare(scenes[0].rows, scenes[1].rows), [scenes]);
  const [changed, only] = useState(false);
  const { nodes, stats, snapshots, retrievals, models } = data;
  const visible = nodes.filter(
    ({ a, b }) =>
      !changed ||
      !a ||
      !b ||
      a.Value !== b.Value ||
      a.Failed !== b.Failed ||
      a.Code !== b.Code ||
      a.Extra?.Business !== b.Extra?.Business ||
      a.Extra?.Status !== b.Extra?.Status ||
      a.Extra?.Retries !== b.Extra?.Retries ||
      a.Extra?.Reason !== b.Extra?.Reason ||
      a.Extra?.HTTPStatus !== b.Extra?.HTTPStatus,
  );
  return (
    <div className="comparison">
      {scenes.map((s, i) => (
        <div key={i}>
          <div className="line">
            <b>
              {i ? "B" : "A"} · {ids[i]}
            </b>
            <Download project={project} trace={ids[i]} />
          </div>
          {s.report && <ReportLine report={s.report} />}
        </div>
      ))}
      <p>
        比较整个保留期的已收记录。按服务、调用路径和同名节点的开始顺序匹配，变化为
        B 减 A。调用跨度从最早开始至最晚结束。
      </p>
      {scenes.some((s) => s.truncated) && (
        <p className="warn">部分链路超出展示上限，下列差异只覆盖已展示部分。</p>
      )}
      {grid(
        "概览|基准 A|对比 B|变化",
        stats.map((s) => (
          <tr key={s.label}>
            <td>{s.label}</td>
            <td>{fmt(s.a)}</td>
            <td>{fmt(s.b)}</td>
            <td>{delta(s.a, s.b)}</td>
          </tr>
        )),
      )}
      <div className="line">
        <h3>调用节点</h3>
        <span>
          新增 {nodes.filter((x) => !x.a).length} · 移除{" "}
          {nodes.filter((x) => !x.b).length}
        </span>
        <label>
          <input
            type="checkbox"
            checked={changed}
            onChange={(e) => only(e.target.checked)}
          />{" "}
          仅有差异
        </label>
      </div>
      {visible.length ? (
        grid(
          "调用路径|A 耗时 ms|B 耗时 ms|变化|A 结果|B 结果",
          visible.map(({ key, label, a, b }) => (
            <tr key={key}>
              <td className="wrap-cell">{label}</td>
              <td>{fmt(a?.Value ?? null)}</td>
              <td>{fmt(b?.Value ?? null)}</td>
              <td>{!a ? "新增" : !b ? "移除" : delta(a.Value, b.Value)}</td>
              <td className="wrap-cell">{result(a)}</td>
              <td className="wrap-cell">{result(b)}</td>
            </tr>
          )),
        )
      ) : (
        <p>{changed ? "未发现节点差异" : "没有调用节点"}</p>
      )}
      <h3>快照 JSON 差异</h3>
      {snapshots.limited && <p className="warn">仅列出前 500 个变化字段。</p>}
      {snapshots.items.length ? (
        grid(
          "快照|JSON 路径|变化|A 值|B 值",
          snapshots.items.map((d, i) => (
            <tr key={i}>
              <td className="wrap-cell">{d.label}</td>
              <td className="wrap-cell">{d.path}</td>
              <td>
                {d.a === undefined
                  ? "新增"
                  : d.b === undefined
                    ? "移除"
                    : "修改"}
              </td>
              <td className="wrap-cell">{d.a ?? "—"}</td>
              <td className="wrap-cell">{d.b ?? "—"}</td>
            </tr>
          )),
        )
      ) : (
        <p>
          {data.snapshotCount ? "已记录的快照相同" : "没有输入、步骤或输出快照"}
        </p>
      )}
      {models.length > 0 && (
        <>
          <h3>模型用量</h3>
          {grid(
            "调用 / 模型|A 输入 / 输出|B 输入 / 输出|A 耗时 ms|B 耗时 ms",
            models.map(({ a, b, label, key }) => (
              <tr key={key}>
                <td className="wrap-cell">{label}</td>
                <td>{model(a)}</td>
                <td>{model(b)}</td>
                <td>{fmt(a?.Value ?? null)}</td>
                <td>{fmt(b?.Value ?? null)}</td>
              </tr>
            )),
          )}
        </>
      )}
      {retrievals.length > 0 && <h3>RAG 召回对比</h3>}
      {retrievals.map((r) => (
        <details key={r.key} open={retrievals.length === 1}>
          <summary>
            {r.label} · {r.before.docs.size} → {r.after.docs.size} 条
          </summary>
          <p>
            A · {source(r.before)}　 B · {source(r.after)}
          </p>
          {!r.ids.length ? (
            <p>未记录候选文档</p>
          ) : (
            grid(
              "文档 ID|变化|A 顺位 / BM25 / 向量 / 融合 / 分数 / 采用|B 顺位 / BM25 / 向量 / 融合 / 分数 / 采用",
              r.ids.map((key) => {
                const a = r.before.docs.get(key),
                  b = r.after.docs.get(key);
                return (
                  <tr key={key}>
                    <td>{a?.id || b?.id}</td>
                    <td>
                      {!a
                        ? "新增"
                        : !b
                          ? "移除"
                          : a.value === b.value
                            ? "相同"
                            : "变化"}
                    </td>
                    <td>{a?.value || "—"}</td>
                    <td>{b?.value || "—"}</td>
                  </tr>
                );
              }),
            )
          )}
        </details>
      ))}
    </div>
  );
}

export default function Compare({
  project,
  ids,
  submit,
  close,
}: {
  project: string;
  ids: IDs;
  submit: (ids: IDs) => void;
  close: () => void;
}) {
  const [scenes, set] = useState<Scene[]>();
  const [error, fail] = useState("");
  useEffect(() => {
    const ctl = new AbortController();
    set(undefined);
    fail("");
    if (!ids[0] || !ids[1]) return;
    if (ids[0] === ids[1]) {
      fail("请选择两条不同的链路。");
      return;
    }
    Promise.all(
      ids.map(async (id, i) => {
        const r = await fetch(sceneURL(project, id), { signal: ctl.signal });
        if (!r.ok)
          throw Error(
            (i ? "B" : "A") +
              " 链路查询失败，请检查项目、Trace ID 和保留时间。",
          );
        return r.json() as Promise<Scene>;
      }),
    )
      .then((x) => {
        if (!ctl.signal.aborted) set(x);
      })
      .catch((e) => {
        if (!ctl.signal.aborted) fail(e.message);
      });
    return () => ctl.abort();
  }, [ids, project]);
  return (
    <>
      <section className="filters">
        <form
          key={JSON.stringify(ids)}
          className="line"
          onSubmit={(e) => {
            e.preventDefault();
            const form = new FormData(e.currentTarget);
            submit([
              String(form.get("a")).trim(),
              String(form.get("b")).trim(),
            ]);
          }}
        >
          <b>双 Trace 对比</b>
          <input
            name="a"
            aria-label="基准 Trace ID"
            placeholder="基准 Trace ID"
            required
            maxLength={255}
            defaultValue={ids[0]}
          />
          <input
            name="b"
            aria-label="对比 Trace ID"
            placeholder="对比 Trace ID"
            required
            maxLength={255}
            defaultValue={ids[1]}
          />
          <button>开始对比</button>
          <button
            type="button"
            disabled={!scenes}
            onClick={() => submit([ids[1], ids[0]])}
          >
            交换 A / B
          </button>
          <button type="button" onClick={close}>
            关闭对比
          </button>
        </form>
      </section>
      {error ? (
        <p role="alert">{error}</p>
      ) : scenes ? (
        <Results project={project} ids={ids} scenes={scenes} />
      ) : ids.every(Boolean) ? (
        <p>正在读取两条链路…</p>
      ) : (
        <p>填写两个 Trace ID，或从下方链路列表选择。</p>
      )}
    </>
  );
}
