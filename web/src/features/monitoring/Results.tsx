import { tabs } from "../../app/navigation";
import { type Workspace } from "../../app/useWorkspace";
import { fmt, rate, time } from "../../shared/types";
import LogSummary from "../logs/LogSummary";
import { Details } from "./Details";
import { Groups } from "./Groups";
import Trend from "./Trend";
export function Results({ state }: { state: Workspace }) {
  const {
    project,
    view,
    tab,
    f,
    log,
    resource,
    call,
    page,
    live,
    data,
    error,
    detail,
    hover,
    focus,
    fixed,
    from,
    to,
    ok,
    change,
    filter,
    failures,
    t,
    unit,
    total,
    gotoLatest,
  } = state;
  return (
    <>
      {" "}
      {!ok ? (
        <p role="alert">请选择有效起止时间，最长 366 天。</p>
      ) : error ? (
        <p role="alert">{error}</p>
      ) : !data || !t ? (
        <p>查询中…</p>
      ) : (
        <>
          <div className="line meta">
            <b>
              {project} / {tabs[tab]}
            </b>
            <span>
              {time(from)} 至 {time(to)}
            </span>
            {!log && <span>间隔 {data.step / 1000} 秒</span>}
            {resource && (
              <span>
                {f.service === "WSL"
                  ? "主机总占用，包含其他项目"
                  : "按进程采样，CPU 每个逻辑核为 100%"}
              </span>
            )}
            <div className="spacer" />
            {!fixed && live && (page > 0 || detail > 0) && (
              <span>翻页或展开时暂停刷新</span>
            )}
            {data.latest > 0 && (
              <button className="link" onClick={() => gotoLatest(data.latest)}>
                跳到最近一条 · {time(data.latest)}
              </button>
            )}
          </div>
          {log && total > 0 && (
            <LogSummary data={data} to={to} select={filter} />
          )}
          {call && (
            <section className="metrics">
              {[
                ["请求总量", fmt(total)],
                ["成功量", fmt(t.Success)],
                ...(t.BusinessSuccess +
                  t.BusinessFailed +
                  t.Degraded +
                  t.Inactive >
                0
                  ? [
                      ["业务成功", fmt(t.BusinessSuccess)],
                      ["业务失败", fmt(t.BusinessFailed)],
                      ["降级", fmt(t.Degraded)],
                      ["跳过及取消", fmt(t.Inactive)],
                    ]
                  : []),
                ["失败量", fmt(t.Failed)],
                [
                  "成功率",
                  t.Success + t.Failed ? fmt(rate(t, true)) + "%" : "—",
                ],
                [
                  "失败率",
                  t.Success + t.Failed ? fmt(rate(t, false)) + "%" : "—",
                ],
                ["已忽略", fmt(t.Ignored)],
                ["超时量", fmt(t.Timeouts)],
                [
                  "超时率",
                  t.Success + t.Failed
                    ? fmt((100 * t.Timeouts) / (t.Success + t.Failed)) + "%"
                    : "—",
                ],
                ["重试次数", fmt(t.Retries)],
                ["平均耗时", t.Success + t.Failed ? fmt(t.Avg) + " ms" : "—"],
                ["最大耗时", t.Success + t.Failed ? fmt(t.Max) + " ms" : "—"],
                ["P95", t.Success + t.Failed ? fmt(t.P95) + " ms" : "—"],
                ["P99", t.Success + t.Failed ? fmt(t.P99) + " ms" : "—"],
              ].map(([key, n]) => (
                <div key={key}>
                  <small>{key}</small>
                  {key === "失败量" && t.Failed ? (
                    <button className="danger" onClick={failures}>
                      {n}
                    </button>
                  ) : (
                    <b>{n}</b>
                  )}
                </div>
              ))}
            </section>
          )}
          {!log && total > 0 && (
            <section className="charts">
              {(call ? ["量", "率", "耗时"] : ["数值"]).map((v) => (
                <Trend
                  key={v}
                  series={data.series}
                  drill={(at) =>
                    change(
                      {
                        ...view,
                        window: [at, Math.min(to, at + data.step)],
                      },
                      true,
                    )
                  }
                  hover={hover}
                  focus={focus}
                  variant={v}
                  unit={v === "率" ? "%" : v === "量" ? "" : unit}
                />
              ))}
            </section>
          )}
          <Groups state={state} />
          <Details state={state} />{" "}
        </>
      )}
    </>
  );
}
