import { fmt, time, type Result } from "../../shared/types";

export const methods: Record<string, string> = {
  "BM25.Retrieve": "BM25 关键词检索",
  "Milvus.RetrieveByUser": "Milvus 用户检索",
  "Milvus.Retrieve": "Milvus 向量检索",
  "RRF.Retrieve": "RRF 融合",
};

export default function LogSummary({
  data,
  to,
  select,
}: {
  data: Result;
  to: number;
  select: (key: string, value: string, history: boolean) => void;
}) {
  const { Levels, Methods, Timeline } = data.summary;
  const peak = Math.max(1, ...Timeline.map((b) => b.Count));
  return (
    <section className="box log-summary" aria-label="日志分布">
      <div className="line">
        <b>日志量 {fmt(data.total.Count)}</b>
        {["DEBUG", "INFO", "WARN", "ERROR"].map((level) => (
          <button
            key={level}
            disabled={!Levels[level]}
            className={
              level === "ERROR" ? "danger" : level === "WARN" ? "warn" : ""
            }
            onClick={() => select("level", level, true)}
          >
            {level} {fmt(Levels[level] || 0)}
          </button>
        ))}
        <div className="spacer" />
        <small>
          每格 {fmt(data.step / 1000)} 秒 · 峰值 {fmt(peak)} 条
        </small>
      </div>
      <div className="histogram">
        {Timeline.map((b) => {
          const title =
            time(b.At) +
            " 至 " +
            time(Math.min(to, b.At + data.step)) +
            " · " +
            fmt(b.Count) +
            " 条 · WARN " +
            b.Warnings +
            " · ERROR " +
            b.Errors;
          return (
            <div key={b.At} title={title} role="img" aria-label={title}>
              {[b.Errors, b.Warnings, b.Count - b.Errors - b.Warnings].map(
                (n, i) =>
                  n > 0 && (
                    <i
                      className={"band-" + i}
                      key={i}
                      style={{ height: (100 * n) / peak + "%" }}
                    />
                  ),
              )}
            </div>
          );
        })}
      </div>
      <div className="line">
        <small>按检索方式</small>
        {Object.entries(methods).map(
          ([key, label]) =>
            Methods[key] > 0 && (
              <button
                key={key}
                className="link"
                onClick={() => select("func", key, true)}
              >
                {label} {fmt(Methods[key])}
              </button>
            ),
        )}
        {!!Methods[""] && <small>其他 / 未标注 {fmt(Methods[""])}</small>}
      </div>
    </section>
  );
}
