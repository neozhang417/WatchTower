import { settings } from "../shared/settings";
import { initial, tabs } from "./navigation";
import { type Workspace } from "./useWorkspace";
export function Header({ state }: { state: Workspace }) {
  const {
    projects,
    project,
    choose,
    view,
    tab,
    alarms,
    firing,
    range,
    setRange,
    start,
    setStart,
    end,
    setEnd,
    live,
    follow,
    fixed,
    reset,
    change,
    navigate,
  } = state;
  return (
    <>
      {" "}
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
              {settings.refreshMs / 1000} 秒刷新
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
    </>
  );
}
