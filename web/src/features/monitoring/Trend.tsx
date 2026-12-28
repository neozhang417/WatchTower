import type { Stats } from "../../shared/types";
import { fmt, rate, time } from "../../shared/types";
type Props = {
  series: Stats[];
  hover: number;
  focus: (i: number) => void;
  variant: string;
  unit: string;
  drill: (at: number) => void;
};
export default function Trend({
  series,
  hover,
  focus,
  variant,
  unit,
  drill,
}: Props) {
  const n = series.length;
  const lines: [string, string, (s: Stats) => number | null][] =
    variant === "量"
      ? [
          ["请求量", "#1767b7", (s) => s.Count],
          ["成功量", "#08836c", (s) => s.Success],
          ["失败量", "#c64028", (s) => s.Failed],
        ]
      : variant === "率"
        ? [
            ["成功率", "#08836c", (s) => rate(s, true)],
            ["失败率", "#c64028", (s) => rate(s, false)],
          ]
        : variant === "耗时"
          ? [
              ["P95", "#1767b7", (s) => (s.Count > s.Ignored ? s.P95 : null)],
              ["P99", "#8751be", (s) => (s.Count > s.Ignored ? s.P99 : null)],
            ]
          : [
              ["平均值", "#1767b7", (s) => (s.Count ? s.Avg : null)],
              ["最大值", "#b77318", (s) => (s.Count ? s.Max : null)],
            ];
  const xs = (i: number) => (n < 2 ? 240 : (i * 480) / (n - 1));
  const top =
    variant === "率"
      ? 100
      : Math.max(1, ...lines.flatMap((l) => series.map((s) => l[2](s) ?? 0)));
  const ys = (v: number) => 116 - (v / top) * 110;
  const i = hover >= 0 && hover < n ? hover : n - 1;
  const stamp = (j: number) =>
    time(+series[j].Label).slice(
      +series[n - 1].Label - +series[0].Label > 86400000 ? 5 : 11,
      19,
    );
  return (
    <div className="trend">
      <div className="line legend">
        {lines.map(([label, color, f]) => (
          <span key={label} style={{ color }}>
            ● {label}{" "}
            <b>
              {fmt(f(series[i]))}
              {unit}
            </b>
          </span>
        ))}
        <small>{stamp(i)}</small>
      </div>
      <div className="plot">
        <aside>
          <span>{fmt(top)}</span>
          <span>{fmt(top / 2)}</span>
          <span>0</span>
        </aside>
        <svg
          aria-label="点击时间点下钻"
          onClick={(e) => {
            const b = e.currentTarget.getBoundingClientRect();
            const index = Math.round(
              ((e.clientX - b.left) / b.width) * (n - 1),
            );
            if (series[index]) drill(+series[index].Label);
          }}
          viewBox="0 0 480 120"
          preserveAspectRatio="none"
          onMouseMove={(e) => {
            const b = e.currentTarget.getBoundingClientRect();
            focus(Math.round(((e.clientX - b.left) / b.width) * (n - 1)));
          }}
          onMouseLeave={() => focus(-1)}
        >
          {[6, 61, 116].map((y) => (
            <path key={y} d={"M0 " + y + "H480"} stroke="#dbe2e9" />
          ))}
          {lines.map(([name, color, f]) => {
            let d = "",
              pen = false;
            const dots = series.map((s, j) => {
              const v = f(s);
              if (v == null) {
                pen = false;
                return null;
              }
              d += (pen ? "L" : "M") + xs(j) + " " + ys(v);
              pen = true;
              return (
                <circle
                  key={j}
                  cx={xs(j)}
                  cy={ys(v)}
                  r={i === j ? 3 : 1.5}
                  fill={color}
                />
              );
            });
            return (
              <g key={name}>
                <path
                  d={d}
                  stroke={color}
                  fill="none"
                  strokeWidth="1.8"
                  vectorEffect="non-scaling-stroke"
                />
                {dots}
              </g>
            );
          })}
          <path
            d={"M" + xs(i) + " 0v118"}
            stroke="#8796a8"
            strokeDasharray="4 3"
          />
        </svg>
      </div>
      <footer>
        <span>{stamp(0)}</span>
        <span>{stamp(n - 1)}</span>
      </footer>
    </div>
  );
}
