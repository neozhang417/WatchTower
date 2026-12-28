import { useState } from "react";
import { type Row, time } from "../../shared/types";

export function highlight(s: string, q: string) {
  if (!q) return s;
  const re = new RegExp(
    "(" + q.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")",
    "gi",
  );
  return s.split(re).map((t, i) => (i % 2 ? <mark key={i}>{t}</mark> : t));
}
function save(rows: Row[], csv: boolean) {
  const fields = [
    "At",
    "Service",
    "Level",
    "Trace",
    "User",
    "Agent",
    "Function",
    "Message",
    "Extra",
  ] as const;
  const quote = (x: unknown) => {
    let s = typeof x === "object" ? JSON.stringify(x) : String(x ?? "");
    if (/^\s*[=+@-]/.test(s)) s = "'" + s;
    return '"' + s.replaceAll('"', '""') + '"';
  };
  const text = csv
    ? "\uFEFF" +
      [
        fields.join(","),
        ...rows.map((r) => fields.map((k) => quote(r[k])).join(",")),
      ].join("\r\n")
    : JSON.stringify(rows, null, 2);
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([text], { type: csv ? "text/csv" : "application/json" }),
  );
  a.download = "watchtower-" + Date.now() + (csv ? ".csv" : ".json");
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
export function LogTools({
  expr,
  run,
  rows,
}: {
  expr: string;
  run: (s: string) => void;
  rows: Row[];
}) {
  return (
    <details className="advanced">
      <summary>高级查询与导出</summary>
      <form
        className="line"
        onSubmit={(e) => {
          e.preventDefault();
          run(String(new FormData(e.currentTarget).get("expr")).trim());
        }}
      >
        <input
          aria-label="查询表达式"
          key={expr}
          defaultValue={expr}
          name="expr"
          maxLength={2048}
          placeholder={
            'level = ERROR OR (agent = "Planner" AND payload.hits[0].score < 0.7)'
          }
        />
        <button>应用表达式</button>
        <button
          type="button"
          disabled={!rows.length}
          onClick={() => save(rows, false)}
        >
          本页 JSON
        </button>
        <button
          type="button"
          disabled={!rows.length}
          onClick={() => save(rows, true)}
        >
          本页 CSV
        </button>
      </form>
      <small>
        支持 AND、OR、NOT、IN、括号、数值比较和正则匹配，例如 message ~
        "超时|失败"。可用 duration、user_id、func、trace 和 payload 字段。
      </small>
    </details>
  );
}
export function ContextRows({ row }: { row: Row }) {
  const [list, set] = useState<Row[]>();
  const [hint, msg] = useState("");
  return (
    <div onClick={(e) => e.stopPropagation()}>
      <div className="line">
        <button
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(JSON.stringify(row));
              msg("已复制");
            } catch {
              msg("复制失败");
            }
          }}
        >
          复制日志
        </button>
        <button
          onClick={async () => {
            if (list) {
              set(undefined);
              return;
            }
            try {
              const r = await fetch(
                "/api/context?" +
                  new URLSearchParams({
                    project: row.Project,
                    id: String(row.ID),
                  }),
              );
              if (!r.ok) throw Error();
              set(await r.json());
              msg("");
            } catch {
              msg("读取失败");
            }
          }}
        >
          {list ? "收起上下文" : "前后各 50 条"}
        </button>
        <small>{hint}</small>
      </div>
      {list && (
        <div className="scroll">
          <small>同一服务，按时间排序，不限当前筛选</small>
          {list.map((e) => (
            <pre key={e.ID} className={e.ID === row.ID ? "active" : ""}>
              {time(e.At)} {e.Level} {e.Message}
            </pre>
          ))}
        </div>
      )}
    </div>
  );
}
