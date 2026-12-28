import { useEffect, useState } from "react";
import { time } from "../../shared/types";
type Receipt = {
  Project: string;
  Service: string;
  Reason: string;
  Last: number;
  Batches: number;
};
const reasons: Record<string, string> = {
  accepted: "已接收",
  "unknown project": "未知项目",
  "unknown service": "未知服务",
  "unknown kind": "未知事件类型",
  "invalid batch ID": "批次 ID 超长",
  "invalid batch": "批次格式或大小异常",
  "invalid payload": "JSON 内容无效",
  "invalid level": "日志等级无效",
  "invalid timestamp": "时间戳无效",
  "invalid fields": "字段无效",
  "invalid analysis": "分析数据无效",
  "storage unavailable": "存储失败",
};
export default function Diagnostics({
  project,
  clock,
}: {
  project: string;
  clock: number;
}) {
  const [rows, set] = useState<Receipt[]>();
  const [error, fail] = useState(false);
  useEffect(() => {
    const ctl = new AbortController();
    fetch("/api/diagnostics?" + new URLSearchParams({ project }), {
      signal: ctl.signal,
    })
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((v) => {
        if (!ctl.signal.aborted) {
          set(v);
          fail(false);
        }
      })
      .catch(() => {
        if (!ctl.signal.aborted) fail(true);
      });
    return () => ctl.abort();
  }, [project, clock]);
  return (
    <section className="scroll">
      <h3>
        采集诊断{" "}
        <small>
          本次启动以来 · 含重试批次 · 无法识别来源的拒收在所有项目显示
        </small>
      </h3>
      {error ? (
        <p role="alert">读取采集诊断失败</p>
      ) : !rows?.length ? (
        <p>{rows ? "暂无上报批次" : "查询中…"}</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>项目</th>
              <th>服务</th>
              <th>处理结果</th>
              <th>批次</th>
              <th>最后上报</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((x) => (
              <tr key={JSON.stringify([x.Project, x.Service, x.Reason])}>
                <td>{x.Project || "未知"}</td>
                <td>{x.Service || "未知"}</td>
                <td className={x.Reason === "accepted" ? "" : "danger"}>
                  {reasons[x.Reason] || x.Reason}
                </td>
                <td>{x.Batches}</td>
                <td>{time(x.Last)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
