import { labels } from "../../app/navigation";
import { type Workspace } from "../../app/useWorkspace";
import { fmt, rate } from "../../shared/types";
export function Groups({ state }: { state: Workspace }) {
  const {
    view,
    group,
    f,
    log,
    metric,
    call,
    data,
    change,
    filter,
    unit,
    total,
  } = state;
  if (!data) return null;
  return (
    <>
      {" "}
      {!log && total > 0 && (
        <section className="box">
          <h3>
            分组统计 <small>按数量排序，最多 {data.groupLimit ?? 200} 组</small>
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
                            {rate(g, b) == null ? "—" : fmt(rate(g, b)) + "%"}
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
    </>
  );
}
