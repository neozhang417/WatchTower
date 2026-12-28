import { Alerts } from "../features/alerts/Alerts";
import Insights from "../features/analysis/Insights";
import Incidents from "../features/logs/Incidents";
import { Filters } from "../features/monitoring/Filters";
import { Results } from "../features/monitoring/Results";
import AgentDebug from "../features/traces/AgentDebug";
import { Header } from "./Header";
import { initial, when } from "./navigation";
import { useWorkspace } from "./useWorkspace";
export default function App() {
  const state = useWorkspace();
  const {
    project,
    view,
    setView,
    tab,
    kind,
    f,
    alarms,
    mode,
    incidentFocus,
    setIncidentFocus,
    clock,
    tick,
    back,
    from,
    to,
    ok,
    change,
    goBack,
  } = state;
  return (
    <>
      <Header state={state} />{" "}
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
            <Filters state={state} />
            <Results state={state} />
          </>
        )}
      </main>
    </>
  );
}
