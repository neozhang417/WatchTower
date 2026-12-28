import { initial, labels, tabs } from "../../app/navigation";
import { type Workspace } from "../../app/useWorkspace";
import { OutcomeFilters } from "../../shared/Outcome";
import { methods } from "../logs/LogSummary";
import { LogTools } from "../logs/LogTools";
export function Filters({ state }: { state: Workspace }) {
  const {
    project,
    view,
    tab,
    kind,
    group,
    f,
    log,
    resource,
    metric,
    call,
    setIncidentFocus,
    data,
    field,
    setField,
    text,
    input,
    back,
    saved,
    showRules,
    toggle,
    change,
    filter,
    goBack,
    updateSaved,
    rule,
    dims,
    extra,
    services,
  } = state;
  return (
    <>
      {" "}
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
              {(call ? [...dims, "status", "business"] : dims).map((d) => (
                <option key={d} value={d}>
                  按{metric && d === "name" ? "指标" : labels[d]}分组
                </option>
              ))}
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
                  project === "ZTimer" && target.filters.service === "xtimer"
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
            <button onClick={() => change({ ...view, window: undefined })}>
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
                  if (confirm("删除监控项 " + n + "？")) updateSaved(n, true);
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
    </>
  );
}
