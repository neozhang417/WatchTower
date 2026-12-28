import { useEffect, useState } from "react";
import { api } from "../../shared/api";
import { settings } from "../../shared/settings";
import { time } from "../../shared/types";
type Target = { User: string; Agent: string; Function: string };
type Grant = Target & { ID: string; Service: string; Expires: number };
const fields = { User: "用户 ID", Agent: "Agent", Function: "函数" };
export function Grants({ project }: { project: string }) {
  const [rules, set] = useState<Grant[]>([]);
  const [services, options] = useState<string[]>([]);
  const [error, fail] = useState("");
  const [busy, wait] = useState(false);
  const [version, refresh] = useState(0);
  const base = "/api/debug?" + new URLSearchParams({ project });
  useEffect(() => {
    let active = true;
    const load = () =>
      api<Grant[]>(base)
        .then((x) => {
          if (active) set(x);
        })
        .catch(() => {
          if (active) fail("读取规则失败");
        });
    load();
    const timer = setInterval(load, settings.refreshMs);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [base, version]);
  useEffect(() => {
    api<string[]>("/api/services?" + new URLSearchParams({ project }))
      .then(options)
      .catch(() => fail("读取服务列表失败"));
  }, [project]);
  async function update(service: string, id: string, body?: object) {
    wait(true);
    fail("");
    try {
      await api(base + "&" + new URLSearchParams({ service, id }), {
        method: id ? "DELETE" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body || {}),
      });
      refresh((n) => n + 1);
    } catch {
      fail("更新失败，请检查目标、期限或规则数量。");
    } finally {
      wait(false);
    }
  }
  return (
    <section className="filters debug-rules">
      <details>
        <summary>动态 DEBUG · {rules.length} 条生效规则</summary>
        <p>
          同一规则中的条件须全部匹配。SDK 每 3
          秒同步，仅调整平台上报。规则到期或服务端重启后失效。
        </p>
        <form
          className="line"
          onSubmit={(e) => {
            e.preventDefault();
            const d = Object.fromEntries(new FormData(e.currentTarget));
            if (![d.User, d.Agent, d.Function].some((v) => String(v).trim())) {
              fail("请至少填写用户 ID、Agent 或函数中的一项");
              return;
            }
            update(String(d.service), "", { ...d, Minutes: Number(d.Minutes) });
          }}
        >
          <select required aria-label="调试服务" name="service">
            {services.map((s) => (
              <option key={s}>{s}</option>
            ))}
          </select>
          {Object.entries(fields).map(([k, v]) => (
            <input
              key={k}
              name={k}
              aria-label={"调试" + v}
              placeholder={v}
              maxLength={256}
            />
          ))}
          <select name="Minutes" aria-label="调试时长">
            {[5, 15, 30, 60].map((n) => (
              <option key={n} value={n}>
                {n} 分钟
              </option>
            ))}
          </select>
          <button disabled={busy || !services.length}>开启 DEBUG</button>
        </form>
        {rules.map((x) => (
          <div className="line grant" key={x.ID}>
            <b>{x.Service}</b>
            {Object.entries(fields).map(
              ([k, v]) =>
                x[k as keyof Target] && (
                  <span key={k}>
                    {v} · {x[k as keyof Target]}
                  </span>
                ),
            )}
            <small>{time(x.Expires)} 到期</small>
            <button
              className="link"
              disabled={busy}
              onClick={() => update(x.Service, x.ID)}
            >
              停止调试
            </button>
          </div>
        ))}
      </details>
      {error && <p role="alert">{error}</p>}
    </section>
  );
}
