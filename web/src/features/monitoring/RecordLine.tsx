import { labels } from "../../app/navigation";
import { Outcome } from "../../shared/Outcome";
import { Payload } from "../../shared/Payload";
import type { Row, Rule } from "../../shared/types";
import { fmt, time } from "../../shared/types";
import { methods } from "../logs/LogSummary";
import { ContextRows, highlight } from "../logs/LogTools";
export function RecordLine({
  e,
  log,
  call,
  kind,
  children,
  unit,
  detail,
  expand,
  goLogs,
  inspect,
  keyword,
  rule,
  filter,
}: {
  kind: string;
  children: (e: Row) => void;
  e: Row;
  log: boolean;
  call: boolean;
  unit: string;
  detail: number;
  expand: (i: number) => void;
  keyword: string;
  inspect: (r: Row) => void;
  goLogs: (r: Row) => void;
  rule: (r: Rule, del?: boolean, codes?: string[]) => void;
  filter: (k: string, v: string, h: boolean) => void;
}) {
  const state = log ? (
    e.Level
  ) : call ? (
    e.Ignored ? (
      "已忽略"
    ) : (
      <Outcome row={e} />
    )
  ) : (
    fmt(e.Value) + unit
  );
  const more = detail === e.ID;
  return (
    <>
      <tr
        className={more ? "active" : ""}
        onClick={() => expand(more ? 0 : e.ID)}
      >
        <td>
          {time(e.At)}.{String(e.At % 1000).padStart(3, "0")}
        </td>
        <td>
          {e.Service}
          {log &&
            e.Function &&
            " / " +
              (Object.hasOwn(methods, e.Function)
                ? methods[e.Function]
                : e.Function)}
        </td>
        <td
          className={
            e.Failed || e.Level === "ERROR"
              ? "danger"
              : e.Level === "WARN"
                ? "warn"
                : ""
          }
        >
          {state} {more && e.Extra?.Reason && <div>{e.Extra.Reason}</div>}
        </td>
        <td className="msg">
          {log
            ? highlight(e.Message, keyword)
            : e.Name === "RSS (MiB)" && e.Service === "WSL"
              ? "已用内存 (MiB)"
              : e.Name}
        </td>
        {!log && (
          <td>
            {call
              ? fmt(e.Value) + unit
              : e.Resource || e.Task || e.Agent || "—"}
          </td>
        )}
        <td>
          <button className="link">{more ? "收起" : "详情"}</button>{" "}
          {kind === "agent" && e.Span && (
            <button
              className="link"
              onClick={(ev) => {
                ev.stopPropagation();
                children(e);
              }}
            >
              下钻函数
            </button>
          )}
          {e.Trace && e.Trace !== "[敏感内容已隐藏]" && (
            <button
              className="link"
              onClick={(ev) => {
                ev.stopPropagation();
                inspect(e);
              }}
            >
              调用树
            </button>
          )}
          {e.Trace && e.Trace !== "[敏感内容已隐藏]" && (
            <button
              className="link"
              onClick={(ev) => {
                ev.stopPropagation();
                goLogs(e);
              }}
            >
              {log ? "同链路日志" : "关联日志"}
            </button>
          )}
        </td>
      </tr>
      {more && (
        <tr>
          <td colSpan={log ? 5 : 6} className="detail">
            {call && (
              <small>
                重试 {e.Extra?.Retries || 0} 次 ·{" "}
                {e.Extra?.Timeout || e.Code === "TIMEOUT"
                  ? "超时"
                  : "未标记超时"}
              </small>
            )}
            {log && (
              <>
                <pre>{highlight(e.Message, keyword)}</pre>
                <ContextRows row={e} />
              </>
            )}
            <Payload row={e} />
            <div className="line">
              {Object.entries({
                service: e.Service,
                name: e.Name,
                user: e.User,
                agent: e.Agent,
                func: e.Function,
                task: e.Task,
                resource: e.Resource,
                trace: e.Trace,
                span: e.Span,
                parent: e.Parent,
                code: e.Code,
                ...Object.fromEntries(
                  Object.entries(e.Extra?.Tags || {}).map(([k, v]) => [
                    "tag." + k,
                    v,
                  ]),
                ),
              }).map(
                ([k, v]) =>
                  v && (
                    <button key={k} onClick={() => filter(k, v, true)}>
                      {labels[k] || k} · {v}
                    </button>
                  ),
              )}
              {call && e.Code && (
                <>
                  <button
                    onClick={() => {
                      const codes = prompt(
                        "按当前服务和接口忽略错误码，多个用逗号分隔",
                        e.Code,
                      )
                        ?.split(",")
                        .map((s) => s.trim())
                        .filter(Boolean);
                      if (codes?.length) rule(e, false, codes);
                    }}
                  >
                    批量忽略错误码
                  </button>
                  <button onClick={() => filter("exclude", e.Code, true)}>
                    本次排除
                  </button>
                  {!e.Ignored && (
                    <button
                      onClick={() => {
                        if (
                          confirm(
                            "确认在 " +
                              e.Service +
                              " 的 " +
                              e.Name +
                              " 忽略 " +
                              e.Code +
                              "？原始日志保留。",
                          )
                        )
                          rule(e);
                      }}
                    >
                      忽略此接口的 {e.Code}
                    </button>
                  )}
                </>
              )}
            </div>
          </td>
        </tr>
      )}
    </>
  );
}
