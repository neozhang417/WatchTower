import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { fmt, time, minute, rate } from "./types";
import type { Rule, Stats, Result, Row } from "./types";
import Incidents from "./Incidents";
import LogSummary, { methods } from "./LogSummary";
import AgentDebug, { Payload } from "./AgentDebug";
import { LogTools, ContextRows, highlight } from "./LogTools";
import { Alerts, useAlerts } from "./Alerts";
import Insights from "./Insights";
import { Outcome, OutcomeFilters } from "./Outcome";
import Trend from "./Trend";
import "./style.css";

const tabs: Record<string, string> = {
  in: "被调监控",
  out: "主调监控",
  resource: "资源监控",
  metric: "业务监控",
  log: "日志管理",
  debug: "Agent 调试",
  analysis: "AI 分析",
  runtime: "运行监控",
  alerts: "告警管理",
};
const labels: Record<string, string> = {
  name: "接口 / 操作",
  points: "监控点",
  service: "服务",
  user: "用户 ID",
  func: "函数",
  agent: "Agent",
  resource: "资源 ID",
  task: "任务 ID",
  trace: "Trace ID",
  span: "Span ID",
  parent: "上层调用",
  code: "错误码",
  level: "级别",
  exclude: "排除错误码",
  expr: "高级查询",
  q: "关键词",
  failed: "仅失败",
  status: "执行状态",
  business: "业务结果",
};
type Dict = Record<string, string>;
type View = {
  window?: [number, number];
  ascending?: boolean;
  tab: string;
  kind: string;
  group: string;
  filters: Dict;
};
const initial = (tab: string): View => ({
  tab,
  kind: tab,
  group: tab === "resource" ? "service" : "name",
  filters: tab === "resource" ? { name: "CPU (%)", service: "WSL" } : {},
});
const when = () => Date.now();
function App() {
  const [projects, setProjects] = useState<string[]>([]);
  const [project, choose] = useState("");
  const [view, setView] = useState<View>(initial("in"));
  const { tab, kind, group, filters: f } = view;
  const alarms = useAlerts(project);
  const firing = alarms.rules.filter(
    (x) => x.Active && x.Muted <= Date.now(),
  ).length;
  const mode =
    kind === "task"
      ? "task"
      : tab === "runtime"
        ? "runtime"
        : group === "name"
          ? "sessions"
          : group;
  const log = tab === "log",
    resource = tab === "resource",
    metric = tab === "metric",
    call = !log && !metric && !resource;
  const [incidentFocus, setIncidentFocus] = useState("");
  const [range, setRange] = useState("30"),
    [clock, tick] = useState(when);
  const [start, setStart] = useState(minute(when() - 1800000)),
    [end, setEnd] = useState(minute(when() + 60000));
  const [ceiling, freeze] = useState("");
  const [page, setPage] = useState(0),
    [live, follow] = useState(true);
  const [data, load] = useState<Result>(),
    [error, fail] = useState("");
  const [field, setField] = useState(""),
    [text, input] = useState(""),
    [detail, expand] = useState(0);
  const [hover, focus] = useState(-1),
    [back, setBack] = useState<
      { view: View; page: number; clock: number; ceiling: string }[]
    >([]);
  const [saved, save] = useState<Record<string, Record<string, View>>>(() => {
    try {
      const stored = JSON.parse(localStorage.getItem("wt.rag.views") || "{}");
      if (stored && typeof stored === "object" && !Array.isArray(stored))
        return stored;
    } catch {
      /* Ignore malformed browser state; the query remains usable. */
    }
    return {};
  });
  const [showRules, toggle] = useState(false);
  const fixed = range === "custom";
  const from =
      view.window?.[0] ??
      (fixed ? Date.parse(start) : clock - Number(range) * 60000),
    to = view.window?.[1] ?? (fixed ? Date.parse(end) : clock);
  const ok = from < to && to - from <= 366 * 86400000;
  function reset() {
    freeze("");
    setPage(0);
    expand(0);
    focus(-1);
    input("");
    setField("");
    load(undefined);
    tick(when());
  }
  function change(v: View, history = false) {
    if (history)
      setBack((b) => [
        ...b,
        { view, page, clock, ceiling: data?.ceiling || "" },
      ]);
    else setBack([]);
    reset();
    if (history) tick(clock);
    setView(
      history && view.window && !v.window ? { ...v, window: view.window } : v,
    );
    toggle(false);
  }
  function filter(key: string, v: string, history = false) {
    const filters = { ...f };
    if (v) filters[key] = v;
    else delete filters[key];
    if (key === "points") delete filters.name;
    if (key === "name") delete filters.points;
    if (key === "service" && resource) delete filters.resource;
    change({ ...view, filters }, history);
  }
  function navigate(t: string) {
    const v = initial(t);
    if (!resource && t !== "resource") {
      for (const k of ["service", "agent", "user", "resource", "task", "trace"])
        if (f[k]) v.filters[k] = f[k];
    }
    change({ ...v, window: view.window });
  }
  function children(row: Row) {
    change(
      {
        tab: "in",
        kind: "function",
        group: "func",
        filters: { trace: row.Trace, parent: row.Span },
      },
      true,
    );
  }
  function goBack() {
    const v = back[back.length - 1];
    reset();
    setView(v.view);
    setPage(v.page);
    tick(v.clock);
    freeze(v.ceiling);
    setBack(back.slice(0, -1));
  }
  function inspect(row: Row) {
    change(
      { ...initial("debug"), filters: { trace: row.Trace, span: row.Span } },
      true,
    );
  }
  function goLogs(row: Row) {
    change(
      { ...initial("log"), ascending: true, filters: { trace: row.Trace } },
      true,
    );
  }
  function failures() {
    change({ ...view, group: "code", filters: { ...f, failed: "1" } }, true);
  }
  function updateSaved(name: string, remove = false) {
    const next = {
      ...saved,
      [project]: { ...saved[project], [name]: { ...view, window: undefined } },
    };
    if (remove) delete next[project][name];
    save(next);
    localStorage.setItem("wt.rag.views", JSON.stringify(next));
  }
  async function rule(x: Rule, del = false, codes?: string[]) {
    const body = {
      Project: project,
      Service: x.Service,
      Name: x.Name,
      Code: x.Code,
      Codes: codes,
    };
    try {
      const r = await fetch("/api/rules", {
        method: del ? "DELETE" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      if (!r.ok) throw Error();
      expand(0);
      setPage(0);
      tick(when());
      toggle(true);
    } catch {
      fail("规则保存失败，请重试");
    }
  }
  useEffect(() => {
    fetch("/api/projects")
      .then((r) => r.json())
      .then((list: string[]) => {
        setProjects(list);
        const s = localStorage.getItem("project") || "";
        choose(list.includes(s) ? s : list[0]);
      })
      .catch(() => fail("无法获取项目列表"));
  }, []);
  useEffect(() => {
    if (
      (tab === "debug" && f.trace) ||
      fixed ||
      view.window ||
      !live ||
      page ||
      detail
    )
      return;
    const timer = setInterval(() => {
      if (!document.hidden) {
        freeze("");
        tick(when());
      }
    }, 5000);
    return () => clearInterval(timer);
  }, [fixed, live, page, detail, view.window, tab, f.trace]);
  useEffect(() => {
    if (
      !project ||
      !ok ||
      kind === "task" ||
      kind === "incidents" ||
      ["debug", "analysis", "runtime", "alerts"].includes(tab)
    )
      return;
    const ctl = new AbortController();
    const params = new URLSearchParams({
      ...f,
      project,
      kind,
      group,
      from: String(from),
      to: String(to),
      page: String(page),
      ceiling,
      order: view.ascending ? "asc" : "desc",
    });
    fetch("/api/query?" + params, { signal: ctl.signal })
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((d) => {
        if (!ctl.signal.aborted) {
          load(d);
          fail("");
        }
      })
      .catch(() => {
        if (!ctl.signal.aborted)
          fail(
            f.expr
              ? "查询失败，请检查表达式中的字段、引号和操作符"
              : "查询失败，请检查服务或缩短时间范围",
          );
      });
    return () => ctl.abort();
  }, [project, view, clock, range, start, end, page, ceiling]);
  const dims = log
    ? [
        "func",
        "user",
        "trace",
        "code",
        "span",
        "parent",
        "agent",
        "task",
        "resource",
        "name",
      ]
    : resource
      ? ["service", "resource"]
      : [
          "name",
          "service",
          "agent",
          "func",
          "user",
          "resource",
          "task",
          "code",
          "trace",
          "span",
          "parent",
        ];
  const extra = [
    ...(resource ? [] : ["points", "tag"]),
    ...dims.filter((x) => x !== "service" && (!resource || x !== "name")),
    ...(!resource && !metric ? ["exclude"] : []),
  ];
  const t = data?.total,
    unit = resource
      ? f.name === "CPU (%)"
        ? "%"
        : " MiB"
      : metric
        ? ""
        : " ms";
  const services = resource
    ? ["WSL", ...(data?.services || [])]
    : data?.services || [];
  const total = t?.Count ?? 0;
  function gotoLatest(at: number) {
    change({ ...view, window: undefined });
    setRange("custom");
    setEnd(minute(at + 60000));
    setStart(minute(at - 29 * 60000));
    reset();
  }
  const title = log
    ? "日志明细"
    : metric
      ? "业务指标"
      : resource
        ? "资源使用"
        : "调用明细";
  return (
    <>
      <header>
        <div className="line bar">
          <strong>
            <svg
              viewBox="0 0 24 24"
              width="23"
              height="23"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
            >
              <path d="M2 19h20M5 16V9h3v7m3 0V4h3v12m3 0v-5h3v5" />
            </svg>
            望塔
          </strong>
          <label>
            项目{" "}
            <select
              aria-label="项目"
              value={project}
              onChange={(e) => {
                choose(e.target.value);
                localStorage.setItem("project", e.target.value);
                change(initial(tab));
              }}
            >
              {projects.map((p) => (
                <option key={p}>{p}</option>
              ))}
            </select>
          </label>
          <div className="spacer" />
          {fixed && (
            <>
              <input
                type="datetime-local"
                value={start}
                onChange={(e) => {
                  change({ ...view, window: undefined });
                  setStart(e.target.value);
                }}
              />
              <span>至</span>
              <input
                type="datetime-local"
                value={end}
                onChange={(e) => {
                  change({ ...view, window: undefined });
                  setEnd(e.target.value);
                }}
              />
            </>
          )}
          <select
            aria-label="时间范围"
            value={range}
            onChange={(e) => {
              change({ ...view, window: undefined });
              setRange(e.target.value);
            }}
          >
            <option value="5">最近 5 分钟</option>
            <option value="30">最近 30 分钟</option>
            <option value="60">最近 1 小时</option>
            <option value="custom">自定义时间</option>
          </select>
          {!fixed && (
            <label>
              <input
                type="checkbox"
                checked={live}
                onChange={(e) => {
                  follow(e.target.checked);
                  reset();
                }}
              />{" "}
              5 秒刷新
            </label>
          )}
          <button
            onClick={() => {
              reset();
              alarms.refresh();
            }}
          >
            刷新
          </button>
        </div>
      </header>
      <nav>
        {Object.entries(tabs).map(([key, label]) => (
          <button
            key={key}
            aria-pressed={tab === key}
            onClick={() => navigate(key)}
          >
            {label}
            {key === "alerts" && firing > 0 && (
              <b className="danger"> · {firing}</b>
            )}
          </button>
        ))}
      </nav>
      <main>
        {tab === "alerts" ? (
          <Alerts key={project} state={alarms} project={project} />
        ) : kind === "incidents" ? (
          !ok ? (
            <p role="alert">请选择有效时间</p>
          ) : (
            <Incidents
              key={project + JSON.stringify(f)}
              project={project}
              clock={clock}
              from={from}
              to={to}
              service={f.service || ""}
              page={Number(f.offset || 0)}
              focus={incidentFocus}
              pick={setIncidentFocus}
              go={(service, offset) => {
                setIncidentFocus("");
                setView({
                  ...view,
                  filters: { service, offset: String(offset) },
                });
              }}
              open={(e) =>
                change(
                  {
                    ...initial("debug"),
                    filters: { trace: e.Trace, span: e.Span, scene: "1" },
                  },
                  true,
                )
              }
              back={
                back.length
                  ? goBack
                  : () =>
                      change({
                        ...initial("log"),
                        window: view.window,
                        filters: f.service ? { service: f.service } : {},
                      })
              }
            />
          )
        ) : tab === "analysis" || tab === "runtime" || kind === "task" ? (
          !ok ? (
            <p role="alert">请选择有效时间</p>
          ) : (
            project && (
              <Insights
                key={project + ":" + mode}
                project={project}
                mode={mode}
                clock={clock}
                from={from}
                to={to}
                change={(group) =>
                  change(
                    group === "metric"
                      ? { ...initial("metric"), window: view.window }
                      : { ...view, group },
                  )
                }
                open={(trace, span, at) =>
                  change(
                    {
                      ...initial("debug"),
                      ...(at && (at < from || at >= to)
                        ? {
                            window: [
                              Math.max(0, at - 1800000),
                              Math.min(at + 1800000, 253402300799999),
                            ] as [number, number],
                          }
                        : {}),
                      filters: { trace, span: span || "" },
                    },
                    true,
                  )
                }
              />
            )
          )
        ) : tab === "debug" ? (
          !ok ? (
            <p role="alert">请选择有效起止时间，最长 366 天。</p>
          ) : (
            project && (
              <AgentDebug
                key={project}
                project={project}
                from={from}
                to={to}
                clock={clock}
                trace={f.trace || ""}
                span={f.span}
                full={f.scene === "1"}
                choose={(trace, full) => {
                  setView({
                    ...view,
                    filters: {
                      trace,
                      scene: full ? "1" : "",
                      span: trace === f.trace ? f.span || "" : "",
                    },
                  });
                  tick(when());
                }}
                back={back.length ? goBack : undefined}
              />
            )
          )
        ) : (
          <>
            <section className="filters">
              <div className="line">
                {back.length > 0 && <button onClick={goBack}>← 返回</button>}
                {tab === "in" && (
                  <select
                    aria-label="统计对象"
                    value={kind}
                    onChange={(e) => change({ ...view, kind: e.target.value })}
                  >
                    <option value="in">入口请求</option>
                    <option value="agent">Agent 调用</option>
                    <option value="function">函数调用</option>
                  </select>
                )}
                {log && (
                  <button
                    onClick={() => {
                      setIncidentFocus("");
                      change(
                        {
                          ...view,
                          kind: "incidents",
                          filters: f.service ? { service: f.service } : {},
                        },
                        true,
                      );
                    }}
                  >
                    错误聚类
                  </button>
                )}
                {log && project === "InterviewAgent" && (
                  <select
                    aria-label="检索方式"
                    value={f.func || ""}
                    onChange={(e) => filter("func", e.target.value)}
                  >
                    <option value="">全部检索方式</option>
                    {Object.entries(methods).map(([k, name]) => (
                      <option key={k} value={k}>
                        {name}
                      </option>
                    ))}
                    {f.func && !Object.hasOwn(methods, f.func) && (
                      <option value={f.func}>{f.func}</option>
                    )}
                  </select>
                )}
                <select
                  aria-label="服务"
                  value={f.service || ""}
                  onChange={(e) => filter("service", e.target.value)}
                >
                  {!resource && <option value="">全部服务</option>}
                  {services.map((s) => (
                    <option value={s} key={s}>
                      {s === "WSL" ? "WSL 共享主机" : s}
                    </option>
                  ))}
                </select>
                {call && <OutcomeFilters filters={f} onChange={filter} />}
                {log && (
                  <select
                    aria-label="日志级别"
                    value={f.level || ""}
                    onChange={(e) => filter("level", e.target.value)}
                  >
                    <option value="">全部级别</option>
                    {["DEBUG", "INFO", "WARN", "ERROR"].map((v) => (
                      <option key={v}>{v}</option>
                    ))}
                  </select>
                )}
                {resource && (
                  <select
                    value={f.name}
                    onChange={(e) => filter("name", e.target.value)}
                  >
                    <option>CPU (%)</option>
                    <option value="RSS (MiB)">内存 (MiB)</option>
                  </select>
                )}
                {metric && (
                  <button
                    onClick={() =>
                      change({
                        ...initial("metric"),
                        kind: "task",
                        window: view.window,
                      })
                    }
                  >
                    任务执行
                  </button>
                )}
                {metric && (
                  <select
                    value={f.name || ""}
                    onChange={(e) => filter("name", e.target.value)}
                  >
                    <option value="">全部指标</option>
                    {Array.from(
                      new Set([
                        f.name,
                        ...(group === "name"
                          ? (data?.groups || []).map((g) => g.Label)
                          : []),
                      ]),
                    )
                      .filter(Boolean)
                      .map((n) => (
                        <option key={n}>{n}</option>
                      ))}
                  </select>
                )}
                {log && (
                  <input
                    aria-label="关键词"
                    key={f.q || ""}
                    defaultValue={f.q}
                    placeholder="搜索正文或 JSON，回车查询"
                    onKeyDown={(e) => {
                      if (e.key === "Enter")
                        filter("q", e.currentTarget.value.trim());
                    }}
                  />
                )}
                <select
                  aria-label="添加筛选"
                  value={field}
                  onChange={(e) => setField(e.target.value)}
                >
                  <option value="">＋ 添加筛选</option>
                  {extra.map((d) => (
                    <option key={d} value={d}>
                      {d === "tag" ? "自定义字段" : labels[d]}
                    </option>
                  ))}
                </select>
                {field && (
                  <form
                    className="line"
                    onSubmit={(e) => {
                      e.preventDefault();
                      if (field === "tag") {
                        const [key, ...values] = text.trim().split("=");
                        if (
                          !/^[a-zA-Z_][a-zA-Z0-9_]{0,47}$/.test(key) ||
                          !values.join("=")
                        )
                          return;
                        filter("tag." + key, values.join("="));
                      } else filter(field, text.trim());
                    }}
                  >
                    <input
                      autoFocus
                      required
                      value={text}
                      onChange={(e) => input(e.target.value)}
                      placeholder={
                        field === "tag"
                          ? "字段名=值"
                          : field === "points"
                            ? "多个接口名用逗号分隔"
                            : field === "exclude"
                              ? "多个错误码用逗号分隔"
                              : "精确匹配"
                      }
                    />
                    <button>确定</button>
                  </form>
                )}
                {!log && (
                  <select
                    aria-label="分组"
                    value={group}
                    onChange={(e) => {
                      let key = e.target.value;
                      if (key === "tag") {
                        const tag = prompt("自定义字段名")?.trim();
                        if (!tag || !/^[a-zA-Z_][a-zA-Z0-9_]{0,47}$/.test(tag))
                          return;
                        key = "tag." + tag;
                      }
                      change({ ...view, group: key });
                    }}
                  >
                    <option value="tag">按自定义字段分组</option>
                    {group.startsWith("tag.") && (
                      <option value={group}>{group}</option>
                    )}
                    {(call ? [...dims, "status", "business"] : dims).map(
                      (d) => (
                        <option key={d} value={d}>
                          按{metric && d === "name" ? "指标" : labels[d]}分组
                        </option>
                      ),
                    )}
                  </select>
                )}
                <div className="spacer" />
                <select
                  aria-label="监控项"
                  value=""
                  onChange={(e) => {
                    const key = e.target.value;
                    const target = saved[project]?.[key];
                    if (
                      key &&
                      target &&
                      Object.hasOwn(tabs, target.tab) &&
                      target.filters
                    )
                      change(
                        project === "ZTimer" &&
                          target.filters.service === "xtimer"
                          ? {
                              ...target,
                              filters: { ...target.filters, service: "ztimer" },
                            }
                          : target,
                      );
                  }}
                >
                  <option value="">已存监控项</option>
                  {Object.keys(saved[project] || {}).map((x) => (
                    <option key={x}>{x}</option>
                  ))}
                </select>
                <button
                  onClick={() => {
                    const n = prompt("监控项名称（同名覆盖）")?.trim();
                    if (n) updateSaved(n);
                  }}
                >
                  保存视图
                </button>
                {call && (
                  <button onClick={() => toggle(!showRules)}>
                    忽略规则 ({data?.rules.length || 0})
                  </button>
                )}
                <button className="link" onClick={() => change(initial(tab))}>
                  重置
                </button>
              </div>
              {log && (
                <LogTools
                  rows={data?.rows || []}
                  expr={f.expr || ""}
                  run={(v) => filter("expr", v)}
                />
              )}
              <div className="line chips">
                {view.window && (
                  <button
                    onClick={() => change({ ...view, window: undefined })}
                  >
                    选中时段 ×
                  </button>
                )}
                {Object.entries(f)
                  .filter(
                    ([k]) =>
                      !["service", "level"].includes(k) &&
                      !(log && project === "InterviewAgent" && k === "func") &&
                      !(k === "name" && (resource || metric)),
                  )
                  .map(([k, v]) => (
                    <button key={k} onClick={() => filter(k, "")}>
                      {labels[k] || k} {k === "failed" ? "" : v} ×
                    </button>
                  ))}
                {Object.entries(saved[project] || {})
                  .filter(([, v]) => JSON.stringify(v) === JSON.stringify(view))
                  .map(([n]) => (
                    <button
                      key={n}
                      onClick={() => {
                        if (confirm("删除监控项 " + n + "？"))
                          updateSaved(n, true);
                      }}
                    >
                      {n} ×
                    </button>
                  ))}
              </div>
              {showRules && (
                <div className="rules">
                  仅忽略对应服务和接口的错误，保留日志。可在失败明细中添加。
                  {data?.rules.map((x) => (
                    <div key={JSON.stringify(x)}>
                      {x.Service} · {x.Name} · {x.Code}{" "}
                      <button onClick={() => rule(x, true)}>撤销</button>
                    </div>
                  ))}
                </div>
              )}
            </section>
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
                    <button
                      className="link"
                      onClick={() => gotoLatest(data.latest)}
                    >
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
                          ? fmt((100 * t.Timeouts) / (t.Success + t.Failed)) +
                            "%"
                          : "—",
                      ],
                      ["重试次数", fmt(t.Retries)],
                      [
                        "平均耗时",
                        t.Success + t.Failed ? fmt(t.Avg) + " ms" : "—",
                      ],
                      [
                        "最大耗时",
                        t.Success + t.Failed ? fmt(t.Max) + " ms" : "—",
                      ],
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
                {!log && total > 0 && (
                  <section className="box">
                    <h3>
                      分组统计 <small>按数量排序，最多 200 组</small>
                    </h3>
                    <div className="scroll">
                      <table>
                        <thead>
                          <tr>
                            <th>
                              {metric && group === "name"
                                ? "指标"
                                : labels[group] || group}
                            </th>
                            <th>{call ? "总量" : "样本数"}</th>
                            {call && (
                              <>
                                <th>成功</th>
                                <th>失败</th>
                                <th>已忽略</th>
                                <th>成功率</th>
                                <th>失败率</th>
                              </>
                            )}
                            <th>平均值</th>
                            <th>P95</th>
                            <th>P99</th>
                            <th>最大值</th>
                          </tr>
                        </thead>
                        <tbody>
                          {data.groups?.map((g) => (
                            <tr key={g.Label}>
                              <td>
                                {g.Label ? (
                                  <button
                                    className="link"
                                    onClick={() => filter(group, g.Label, true)}
                                  >
                                    {g.Label}
                                  </button>
                                ) : (
                                  "—"
                                )}
                              </td>
                              <td>{fmt(g.Count)}</td>
                              {call && (
                                <>
                                  <td>{fmt(g.Success)}</td>
                                  <td>
                                    {g.Failed ? (
                                      <button
                                        className="link danger"
                                        onClick={() =>
                                          change(
                                            {
                                              ...view,
                                              group: "code",
                                              filters: {
                                                ...f,
                                                [group]: g.Label,
                                                failed: "1",
                                              },
                                            },
                                            true,
                                          )
                                        }
                                      >
                                        {g.Failed}
                                      </button>
                                    ) : (
                                      0
                                    )}
                                  </td>
                                  <td>{g.Ignored}</td>
                                  {[true, false].map((b) => (
                                    <td key={String(b)}>
                                      {rate(g, b) == null
                                        ? "—"
                                        : fmt(rate(g, b)) + "%"}
                                    </td>
                                  ))}
                                </>
                              )}
                              {[g.Avg, g.P95, g.P99, g.Max].map((v, i) => (
                                <td key={i}>
                                  {g.Count === g.Ignored ? "—" : fmt(v) + unit}
                                </td>
                              ))}
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </section>
                )}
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
                        document
                          .querySelector(".events")
                          ?.parentElement?.scrollTo(0, 0);
                      }}
                    >
                      上一页
                    </button>
                    <span>
                      {page + 1} / {Math.max(1, Math.ceil(total / 80))}
                    </span>
                    <button
                      disabled={(page + 1) * 80 >= total}
                      onClick={() => {
                        freeze(data.ceiling);
                        load(undefined);
                        setPage(page + 1);
                        expand(0);
                        document
                          .querySelector(".events")
                          ?.parentElement?.scrollTo(0, 0);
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
                            <th>
                              {log ? "日志正文" : call ? "接口 / 操作" : "指标"}
                            </th>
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
            )}
          </>
        )}
      </main>
    </>
  );
}
function RecordLine({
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
createRoot(document.getElementById("root")!).render(<App />);
