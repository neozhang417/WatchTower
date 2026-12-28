import { tabs } from "../../app/navigation";
import { type Workspace } from "../../app/useWorkspace";
import { fmt } from "../../shared/types";
import { RecordLine } from "./RecordLine";
export function Details({ state }: { state: Workspace }) {
  const {
    project,
    view,
    tab,
    kind,
    f,
    log,
    call,
    freeze,
    page,
    setPage,
    data,
    load,
    detail,
    expand,
    change,
    filter,
    children,
    inspect,
    goLogs,
    rule,
    unit,
    total,
    title,
  } = state;
  if (!data) return null;
  return (
    <>
      {" "}
      <section className="box">
        <div className="line heading">
          <h3>
            {title} <small>{fmt(total)} 条</small>
          </h3>
          <div className="spacer" />
          {log && (
            <button
              onClick={() =>
                change({ ...view, ascending: !view.ascending }, true)
              }
            >
              {view.ascending ? "时间正序" : "时间倒序"}
            </button>
          )}
          <button
            disabled={!page}
            onClick={() => {
              freeze(data.ceiling);
              load(undefined);
              setPage(page - 1);
              expand(0);
              document.querySelector(".events")?.parentElement?.scrollTo(0, 0);
            }}
          >
            上一页
          </button>
          <span>
            {page + 1} / {Math.max(1, Math.ceil(total / (data.pageSize ?? 80)))}
          </span>
          <button
            disabled={(page + 1) * (data.pageSize ?? 80) >= total}
            onClick={() => {
              freeze(data.ceiling);
              load(undefined);
              setPage(page + 1);
              expand(0);
              document.querySelector(".events")?.parentElement?.scrollTo(0, 0);
            }}
          >
            下一页
          </button>
        </div>
        {total === 0 ? (
          <div className="empty">
            {data.latest
              ? "当前范围没有匹配记录，请调整时间或筛选条件。"
              : "尚未收到" + project + " 的" + tabs[tab] + "数据。"}
          </div>
        ) : (
          <div className="scroll">
            <table className="events">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>{log ? "服务 / 函数" : "服务"}</th>
                  <th>{log ? "级别" : call ? "结果" : "数值"}</th>
                  <th>{log ? "日志正文" : call ? "接口 / 操作" : "指标"}</th>
                  {!log && <th>{call ? "耗时" : "资源 / 任务"}</th>}
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {data.rows?.map((e) => (
                  <RecordLine
                    key={e.ID}
                    {...{
                      e,
                      call,
                      log,
                      kind,
                      children,
                      unit,
                      detail,
                      expand,
                      goLogs,
                      inspect,
                      keyword: f.q || "",
                      filter,
                      rule,
                    }}
                  />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}
