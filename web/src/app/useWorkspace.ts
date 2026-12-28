import { useEffect, useState } from "react";
import { useAlerts } from "../features/alerts/Alerts";
import { settings } from "../shared/settings";
import type { Result, Row, Rule } from "../shared/types";
import { minute } from "../shared/types";
import { initial, when, type View } from "./navigation";
export function useWorkspace() {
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
    }, settings.refreshMs);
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
  return {
    projects,
    project,
    choose,
    view,
    setView,
    tab,
    kind,
    group,
    f,
    alarms,
    firing,
    mode,
    log,
    resource,
    metric,
    call,
    incidentFocus,
    setIncidentFocus,
    range,
    setRange,
    clock,
    tick,
    start,
    setStart,
    end,
    setEnd,
    ceiling,
    freeze,
    page,
    setPage,
    live,
    follow,
    data,
    load,
    error,
    field,
    setField,
    text,
    input,
    detail,
    expand,
    hover,
    focus,
    back,
    saved,
    showRules,
    toggle,
    fixed,
    from,
    to,
    ok,
    reset,
    change,
    filter,
    navigate,
    children,
    goBack,
    inspect,
    goLogs,
    failures,
    updateSaved,
    rule,
    dims,
    extra,
    t,
    unit,
    services,
    total,
    gotoLatest,
    title,
  };
}
export type Workspace = ReturnType<typeof useWorkspace>;
