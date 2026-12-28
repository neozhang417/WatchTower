import { useEffect, useState } from "react";
import { settings } from "../../shared/settings";
import { fmt, time } from "../../shared/types";
const signals: Record<string, string> = {
  errorRate: "入口错误率 %",
  p99: "入口 P99 ms",
  cpu: "窗口最低 CPU %",
  memory: "窗口最低内存 MiB",
  keyword: "日志关键词次数",
  dropped: "SDK 丢弃增量",
  agent: "Agent 失败次数",
  zero: "RAG 零命中次数",
  heartbeat: "心跳中断",
  noData: "监控点无数据",
  business: "业务失败调用数",
  degraded: "降级调用数",
};
function absent(k: string) {
  return k === "heartbeat" || k === "noData";
}
function reading(k: string, n: number) {
  return absent(k) ? (n === 1 ? "无上报" : "有上报") : fmt(n);
}
type Rule = {
  ID: number;
  Service: string;
  Signal: string;
  Keyword: string;
  Threshold: number;
  Minutes: number;
  Last: { Valid: boolean; Float64: number };
  Muted: number;
  Active: boolean;
};
type Change = Rule & { State: string; Value: number; At: number; Rule: number };
export function useAlerts(project: string) {
  const [data, set] = useState<{
    project: string;
    rules: Rule[];
    history: Change[];
  }>();
  const [error, fail] = useState(false);
  const [version, bump] = useState(0);
  const url = "/api/alerts?" + new URLSearchParams({ project });
  useEffect(() => {
    if (!project) return;
    let active = true;
    const load = () =>
      fetch(url)
        .then((r) => {
          if (!r.ok) throw Error();
          return r.json();
        })
        .then((x) => {
          if (active) {
            set({ ...x, project });
            fail(false);
          }
        })
        .catch(() => {
          if (active) fail(true);
        });
    load();
    const t = setInterval(load, settings.alertMs);
    return () => {
      active = false;
      clearInterval(t);
    };
  }, [project, url, version]);
  const view = data?.project === project ? data : undefined;
  return {
    rules: view?.rules || [],
    history: view?.history || [],
    error,
    url,
    refresh: () => bump((n) => n + 1),
  };
}
export function Alerts({
  state,
  project,
}: {
  state: ReturnType<typeof useAlerts>;
  project: string;
}) {
  const [services, set] = useState<string[]>([]);
  const [kind, change] = useState("errorRate");
  const [busy, wait] = useState(false),
    [error, fail] = useState(false);
  useEffect(() => {
    fetch("/api/services?" + new URLSearchParams({ project }))
      .then((r) => r.json())
      .then(set)
      .catch(() => fail(true));
  }, [project]);
  async function update(method: string, body: object) {
    wait(true);
    fail(false);
    try {
      const r = await fetch(state.url, {
        method,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      if (!r.ok) throw Error();
      state.refresh();
    } catch {
      fail(true);
    } finally {
      wait(false);
    }
  }
  return (
    <>
      <section className="filters">
        <form
          className="line"
          onSubmit={(e) => {
            e.preventDefault();
            const form = Object.fromEntries(new FormData(e.currentTarget));
            update("POST", {
              ...form,
              Signal: kind,
              Threshold: Number(form.Threshold || 0),
              Minutes: Number(form.Minutes),
            });
          }}
        >
          <select name="Service" required aria-label="告警服务">
            {[
              ...services,
              ...(["cpu", "memory"].includes(kind) ? ["WSL"] : []),
            ].map((s) => (
              <option key={s}>{s}</option>
            ))}
          </select>
          <select
            aria-label="监测指标"
            value={kind}
            onChange={(e) => change(e.target.value)}
          >
            {Object.entries(signals).map(([k, n]) => (
              <option key={k} value={k}>
                {n}
              </option>
            ))}
          </select>
          {kind === "keyword" && (
            <input name="Keyword" required placeholder="日志关键词" />
          )}
          {absent(kind) ? (
            <input
              key={kind}
              name="Keyword"
              aria-label="监测名称"
              placeholder={
                kind === "heartbeat"
                  ? "心跳名，默认 sdk"
                  : "监控点全名，留空为整个服务"
              }
            />
          ) : (
            <label>
              超过{" "}
              <input
                name="Threshold"
                required
                aria-label="告警阈值"
                type="number"
                min={0}
                step="any"
                defaultValue={0}
              />
            </label>
          )}
          <label>
            最近{" "}
            <input
              name="Minutes"
              type="number"
              min={1}
              max={60}
              required
              defaultValue={5}
            />{" "}
            分钟
          </label>
          <button disabled={busy}>新增规则</button>
        </form>
      </section>
      <div className="line meta">
        <b>{project} / 实时告警</b>每 15
        秒评估一次，独立于页面时间。中断和无数据规则等待一个完整窗口，收到新样本后恢复。静默期间暂停状态切换。
      </div>
      {(error || state.error) && <p role="alert">读取或保存规则失败</p>}
      <section className="scroll">
        <table>
          <thead>
            <tr>
              {["服务", "指标", "阈值", "窗口", "最近值", "状态", "操作"].map(
                (k) => (
                  <th key={k}>{k}</th>
                ),
              )}
            </tr>
          </thead>
          <tbody>
            {state.rules.map((x) => {
              const muted = x.Muted > Date.now();
              return (
                <tr key={x.ID}>
                  <td>{x.Service}</td>
                  <td>
                    {signals[x.Signal]} {x.Keyword}
                  </td>
                  <td>
                    {absent(x.Signal) ? "窗口内无上报" : "> " + x.Threshold}
                  </td>
                  <td>{x.Minutes} 分钟</td>
                  <td>
                    {x.Last.Valid ? reading(x.Signal, x.Last.Float64) : "—"}
                  </td>
                  <td className={x.Active && !muted ? "danger" : ""}>
                    {muted
                      ? "静默至 " + time(x.Muted)
                      : x.Active
                        ? "告警中"
                        : x.Last.Valid
                          ? "正常"
                          : "暂无样本"}
                  </td>
                  <td>
                    <button
                      className="link"
                      disabled={busy}
                      onClick={() =>
                        update("PATCH", { ID: x.ID, Muted: muted ? 0 : 1 })
                      }
                    >
                      {muted
                        ? "解除静默"
                        : "静默 " +
                          (settings.muteMs % 60000 === 0
                            ? settings.muteMs / 60000 + " 分钟"
                            : settings.muteMs / 1000 + " 秒")}
                    </button>
                    <button
                      className="link"
                      disabled={busy}
                      onClick={() => {
                        if (confirm("删除这条告警规则？"))
                          update("DELETE", { ID: x.ID });
                      }}
                    >
                      删除规则
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {!state.rules.length && <div className="empty">暂无告警规则</div>}
      </section>
      <section className="scroll">
        <h3>
          状态变更 <small>最近 100 条</small>
        </h3>
        <table>
          <tbody>
            {state.history.map((x) => (
              <tr key={x.ID}>
                <td>{time(x.At)}</td>
                <td>{x.Service}</td>
                <td>
                  {signals[x.Signal]} {x.Keyword}
                </td>
                <td className={x.State === "触发" ? "danger" : ""}>
                  {x.State}
                </td>
                <td>{reading(x.Signal, x.Value)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}
