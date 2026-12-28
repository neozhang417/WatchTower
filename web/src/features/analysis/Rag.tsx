import {
  DecisionDetail,
  DecisionStats,
  percent,
  source,
  type Decision,
} from "./Decision";
import { Grid, Stat } from "./Tables";

import { useState } from "react";
import { fmt, time, type Row } from "../../shared/types";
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
export function Rag({ rows, open }: { rows: Row[]; open: Props["open"] }) {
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
