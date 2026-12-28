import { type ReactNode } from "react";
import { fmt } from "../../shared/types";
export function Grid({
  labels,
  children,
}: {
  labels: string;
  children: ReactNode;
}) {
  return (
    <section className="scroll">
      <table>
        <thead>
          <tr>
            {labels.split("|").map((s) => (
              <th key={s}>{s}</th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </section>
  );
}
export function Stat({ values }: { values: Record<string, string | number> }) {
  return (
    <section className="metrics">
      {Object.entries(values).map(([k, v]) => (
        <div key={k}>
          <small>{k}</small>
          <b>{typeof v === "string" ? v : fmt(v)}</b>
        </div>
      ))}
    </section>
  );
}
