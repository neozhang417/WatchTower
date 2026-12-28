import { useEffect, useState } from "react";
import { api } from "../../shared/api";
import { OutcomeFilters } from "../../shared/Outcome";
import { time } from "../../shared/types";
import { Download, sceneURL, type Scene } from "../logs/Incidents";
import Compare from "./Compare";
import { Grants } from "./Grants";
import { Inspector } from "./Inspector";
type ListItem = {
  Trace: string;
  At: number;
  Failed: boolean;
  Degraded: boolean;
  BusinessFailed: boolean;
};
type Detail = Scene;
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
