import type { Row } from "./types";
const states: Record<string, string> = {
  SUCCESS: "成功",
  ERROR: "失败",
  DEGRADED: "降级",
  RETRY: "重试",
  SKIPPED: "跳过",
  CANCELLED: "取消",
  TIMEOUT: "超时",
};
export function stateName(s?: string) {
  return s && Object.hasOwn(states, s) ? states[s] : "—";
}
export function Outcome({ row: e }: { row: Row }) {
  const x = e.Extra;
  return (
    <>
      <span
        className={e.Failed ? "danger" : x?.Status === "DEGRADED" ? "warn" : ""}
      >
        {stateName(
          x?.Status ||
            (e.Failed
              ? x?.Timeout || e.Code === "TIMEOUT"
                ? "TIMEOUT"
                : "ERROR"
              : "SUCCESS"),
        )}{" "}
        {e.Failed && e.Code}
      </span>
      {x?.Business && (
        <span className={x.Business === "ERROR" ? "danger" : ""}>
          {" "}
          · 业务{stateName(x.Business)}
        </span>
      )}
      {x?.HTTPStatus && <small> · HTTP {x.HTTPStatus}</small>}
    </>
  );
}
export function OutcomeFilters({
  filters,
  onChange,
}: {
  filters: Record<string, string>;
  onChange?: (k: string, v: string) => void;
}) {
  return (
    <>
      {["status", "business"].map((k) => {
        const props = onChange
          ? {
              value: filters[k] || "",
              onChange: (e: React.ChangeEvent<HTMLSelectElement>) =>
                onChange(k, e.target.value),
            }
          : { defaultValue: filters[k] || "" };
        const label = k === "status" ? "执行状态" : "业务结果";
        return (
          <select key={k} aria-label={label} name={k} {...props}>
            <option value="">全部{label}</option>
            {Object.entries(states)
              .filter(
                ([s]) =>
                  k === "status" || ["SUCCESS", "ERROR", "SKIPPED"].includes(s),
              )
              .map(([s, text]) => (
                <option key={s} value={s}>
                  {text}
                </option>
              ))}
          </select>
        );
      })}
    </>
  );
}
