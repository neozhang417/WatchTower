import { useEffect, useState } from "react";
import { settings } from "../../shared/settings";
import { fmt, time, type Row } from "../../shared/types";
type Example = { Trace: string; Span: string; Message: string; At: number };
type Group = {
  ID: string;
  Site: string;
  Kind: string;
  Class: string;
  Service: string;
  Code: string;
  Pattern: string;
  First: number;
  Last: number;
  Count: number;
  Users: number;
  Trend: number[];
  Examples: Example[];
};
type Report = {
  Events: number;
  Scopes: number;
  Unverified: number;
  Missing: number;
  MissingParents: number;
  MissingSpans: number;
  Truncated: boolean;
  Lost: {
    Input: number;
    Step: number;
    Output: number;
    Log: number;
    Invalid: number;
  };
};
export type Scene = { rows: Row[]; truncated: boolean; report?: Report };
export function sceneURL(project: string, trace: string) {
  return "/api/scene?" + new URLSearchParams({ project, trace });
}
export function Download({
  project,
  trace,
}: {
  project: string;
  trace: string;
}) {
  return (
    <a
      className="scene-link"
      download
      href={sceneURL(project, trace) + "&download=1"}
      title="导出整个保留期的记录，外发前请复查敏感内容"
    >
      导出脱敏现场
    </a>
  );
}
export function ReportLine({ report: r }: { report: Report }) {
  const x = r.Lost;
  const lost = x.Log + x.Step + x.Input + x.Output;
  const incomplete =
    lost + x.Invalid + r.Missing + r.MissingParents + r.MissingSpans > 0 ||
    r.Truncated;
  return (
    <section className="line meta">
      <b className={incomplete ? "danger" : r.Unverified ? "warn" : ""}>
        {incomplete
          ? "现场不完整"
          : r.Unverified || !r.Scopes
            ? "完整性未知"
            : "已核对 SDK 记录"}
      </b>
      <span>
        {r.Events} 条事件 · {r.Scopes} 个本地调用范围
      </span>
      {lost > 0 && (
        <span>
          暂存超限 {lost} 条（输入 {x.Input} · 步骤 {x.Step} · 输出 {x.Output} ·
          日志 {x.Log}）
        </span>
      )}
      {x.Invalid > 0 && <span>格式异常或超长 {x.Invalid} 条</span>}
      {r.Missing > 0 && <span>未匹配 {r.Missing} 条（尚未到达或已过期）</span>}
      {r.MissingParents > 0 && <span>缺少父节点 {r.MissingParents} 个</span>}
      {r.MissingSpans > 0 && <span>缺少调用事件 {r.MissingSpans} 个</span>}
      {r.Unverified > 0 && <span>{r.Unverified} 条没有可核对的采集清单</span>}
      {r.Truncated && <span>页面展示已截断，导出可读取其余记录</span>}
    </section>
  );
}
type Response = {
  groups: number;
  rows: Group[];
  services: string[];
  truncated: boolean;
  days: number;
  samples: number;
};
type Props = {
  project: string;
  from: number;
  to: number;
  clock: number;
  service: string;
  page: number;
  focus: string;
  pick: (id: string) => void;
  go: (service: string, page: number) => void;
  open: (e: Example) => void;
  back: () => void;
};
export default function Incidents({
  project,
  from,
  to,
  clock,
  service,
  page,
  go,
  focus,
  pick,
  open,
  back,
}: Props) {
  const [data, set] = useState<Response>();

  const [error, fail] = useState(false);
  useEffect(() => {
    const ctl = new AbortController();
    const q = new URLSearchParams({
      project,
      from: String(from),
      to: String(to),
      service,
      page: String(page),
    });
    fetch("/api/incidents?" + q, { signal: ctl.signal })
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((d) => {
        if (!ctl.signal.aborted) {
          set(d);
          fail(false);
        }
      })
      .catch(() => {
        if (!ctl.signal.aborted) fail(true);
      });
    return () => ctl.abort();
  }, [project, service, from, to, clock, page]);
  const current = data?.rows.find((g) => g.ID === focus) || data?.rows[0];
  return (
    <>
      <section className="line filters">
        <button onClick={back}>← 日志明细</button>
        <b>错误聚类</b>
        <select
          aria-label="聚类服务"
          value={service}
          onChange={(e) => go(e.target.value, 0)}
        >
          <option value="">全部服务</option>
          {(data?.services || [service].filter(Boolean)).map((s) => (
            <option key={s}>{s}</option>
          ))}
        </select>
        {time(from)} 至 {time(to)}
        <div className="spacer" />
        <span>{data?.groups ?? 0} 组</span>
        <button disabled={!page} onClick={() => go(service, page - 1)}>
          上一页
        </button>
        <button
          disabled={!data || (page + 1) * 100 >= data.groups}
          onClick={() => go(service, page + 1)}
        >
          下一页
        </button>
      </section>
      <p>
        按项目、时间和服务统计 ERROR
        日志、失败调用、降级及业务失败，排除重复完成日志。影响用户按已上报的用户
        ID 去重。
      </p>
      {data?.truncated && (
        <p className="warn">
          仅统计最近 {settings.incidentLimit.toLocaleString("zh-CN")}{" "}
          条异常候选，请缩小时间范围。
        </p>
      )}
      {error ? (
        <p role="alert">错误聚类查询失败</p>
      ) : !data ? (
        <p>查询中…</p>
      ) : !current ? (
        <section className="empty">该范围内没有异常记录</section>
      ) : (
        <>
          <section className="scroll incident-list">
            <table>
              <thead>
                <tr>
                  {[
                    "异常类型 / 错误码",
                    "服务 / 位置",
                    "消息模板",
                    "次数",
                    "影响用户",
                    "趋势",
                    "首次出现",
                    "最近出现",
                  ].map((x) => (
                    <th key={x}>{x}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {data.rows.map((g) => (
                  <tr
                    key={g.ID}
                    className={g === current ? "active" : ""}
                    onClick={() => pick(g.ID)}
                  >
                    <td>
                      <button className="link" aria-pressed={g === current}>
                        {g.Class} {g.Code && g.Code !== g.Class ? g.Code : ""}
                      </button>
                    </td>
                    <td className="wrap-cell">
                      {g.Service} · {g.Site || g.Kind}
                    </td>
                    <td className="wrap-cell">{g.Pattern || "—"}</td>
                    <td>{fmt(g.Count)}</td>
                    <td>{fmt(g.Users)}</td>
                    <td>
                      <div className="incident-trend">
                        {g.Trend.map((n, i) => (
                          <i
                            key={i}
                            style={{
                              height: (100 * n) / Math.max(...g.Trend) + "%",
                            }}
                            title={
                              time(from + Math.floor((i * (to - from)) / 12)) +
                              " · " +
                              n +
                              " 条"
                            }
                          />
                        ))}
                      </div>
                    </td>
                    <td>{time(g.First)}</td>
                    <td>{time(g.Last)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
          <h3>
            代表样本{" "}
            <small>
              每类最多 {data.samples} 条链路 · 现场保留 {data.days} 天 ·
              普通日志仍按原周期保留
            </small>
          </h3>
          <section className="scroll">
            <table>
              <thead>
                <tr>
                  <th>时间</th>
                  <th>样本</th>
                  <th>Trace ID</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {current.Examples.map((e, i) => (
                  <tr key={i}>
                    <td>{time(e.At)}</td>
                    <td className="wrap-cell">
                      {e.Message || current.Site || current.Class}
                    </td>
                    <td>{e.Trace || "未关联"}</td>
                    <td>
                      {e.Trace && (
                        <>
                          <button className="link" onClick={() => open(e)}>
                            查看现场
                          </button>{" "}
                          <Download project={project} trace={e.Trace} />
                        </>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        </>
      )}
    </>
  );
}
