import { stateName } from "../../shared/Outcome";
import { fmt } from "../../shared/types";
type Route = {
  Name: string;
  Status: string;
  Reason: string;
  Hits: number;
  Millis: number;
};
export type Decision = {
  Source: "document" | "fallback" | "bypass";
  Reason?: string;
  Routes?: Route[];
  AfterDedup: number;
  Rerank?: Route;
  SelectedBy?: string[];
};
const sources = {
  document: "题库原题",
  fallback: "LLM 兜底",
  bypass: "主动跳过",
};
export function source(d?: Decision) {
  return d ? sources[d.Source] : "—";
}
export function percent(a: number, b: number) {
  return b ? fmt((100 * a) / b) + "%" : "—";
}
function attempted(x: Route) {
  return x.Status !== "SKIPPED";
}
function degraded(x: Route) {
  return attempted(x) && x.Status !== "SUCCESS";
}

export function DecisionStats({ decisions }: { decisions: Decision[] }) {
  if (!decisions.length) return null;
  const eligible = decisions.filter((d) => d.Source !== "bypass"),
    n = eligible.length;
  const docs = eligible.filter((d) => d.Source === "document");
  const ranks = eligible.flatMap((d) =>
    d.Rerank && attempted(d.Rerank) ? [d.Rerank] : [],
  );
  const routes = new Map<string, Route[]>();
  for (const d of eligible)
    for (const r of d.Routes || []) {
      if (!routes.has(r.Name)) routes.set(r.Name, []);
      if (attempted(r)) routes.get(r.Name)!.push(r);
    }
  return (
    <section className="scroll">
      <div className="line meta">
        <b>出题决策</b>参与检索 {n} · 主动跳过 {decisions.length - n} · 题库采用{" "}
        {percent(docs.length, n)} · LLM 兜底 {percent(n - docs.length, n)} ·
        重排降级 {percent(ranks.filter(degraded).length, ranks.length)}
      </div>
      {routes.size > 0 && (
        <table>
          <thead>
            <tr>
              <th>渠道</th>
              <th>参与次数</th>
              <th>失败或降级率</th>
              <th>平均耗时 ms</th>
              <th>原题贡献率</th>
            </tr>
          </thead>
          <tbody>
            {Array.from(routes, ([key, rs]) => (
              <tr key={key}>
                <td>{key}</td>
                <td>{rs.length}</td>
                <td>{percent(rs.filter(degraded).length, rs.length)}</td>
                <td>
                  {fmt(
                    rs.length
                      ? rs.reduce((a, b) => a + b.Millis, 0) / rs.length
                      : null,
                  )}
                </td>
                <td>
                  {percent(
                    docs.filter((d) => d.SelectedBy?.includes(key)).length,
                    docs.length,
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <small>
        仅统计已上报决策的方向。原题贡献率按采用的原题计，多路共同召回时分别计入。
      </small>
    </section>
  );
}
export function DecisionDetail({ value: d }: { value?: Decision }) {
  if (!d) return null;
  const routes = d.Routes || [];
  return (
    <section className="scroll">
      <p>
        <b>{source(d)}</b> {d.Reason} {d.SelectedBy?.join(" + ")}
      </p>
      {routes.length > 0 && (
        <table>
          <thead>
            <tr>
              <th>阶段</th>
              <th>结果</th>
              <th>耗时 ms</th>
              <th>原因</th>
            </tr>
          </thead>
          <tbody>
            {routes.map((r) => (
              <tr key={r.Name}>
                <td>{r.Name}</td>
                <td className={degraded(r) ? "warn" : ""}>
                  {stateName(r.Status)} · {r.Hits} 条
                </td>
                <td>{fmt(r.Millis)}</td>
                <td>{r.Reason}</td>
              </tr>
            ))}
            <tr>
              <td>文档去重</td>
              <td colSpan={3}>
                {routes.reduce((n, x) => n + x.Hits, 0)} → {d.AfterDedup}
              </td>
            </tr>
            {d.Rerank && (
              <tr>
                <td>重排 · {d.Rerank.Name}</td>
                <td className={degraded(d.Rerank) ? "warn" : ""}>
                  {stateName(d.Rerank.Status)}
                </td>
                <td>{fmt(d.Rerank.Millis)}</td>
                <td>{d.Rerank.Reason}</td>
              </tr>
            )}
          </tbody>
        </table>
      )}
    </section>
  );
}
