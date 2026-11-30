import { useId } from "react";

/** Gráfica de líneas en SVG, sin bibliotecas: una o varias series por día. */
export interface Series {
  label: string;
  color: string;
  points: { day: string; value: number }[];
}

export default function TrendChart({ title, series, unit = "", height = 140 }: { title: string; series: Series[]; unit?: string; height?: number }) {
  const uid = useId().replace(/[^a-zA-Z0-9]/g, "");
  const days = Array.from(new Set(series.flatMap((s) => s.points.map((p) => p.day)))).sort();
  const width = 560;
  const pad = { l: 36, r: 8, t: 8, b: 20 };
  if (days.length === 0) {
    return <p className="muted small">{title}: aún no hay datos (se toma una instantánea cada día).</p>;
  }
  const max = Math.max(1, ...series.flatMap((s) => s.points.map((p) => p.value)));
  const x = (d: string) => pad.l + (days.length === 1 ? (width - pad.l - pad.r) / 2 : (days.indexOf(d) * (width - pad.l - pad.r)) / (days.length - 1));
  const y = (v: number) => pad.t + (height - pad.t - pad.b) * (1 - v / max);
  const last = series.map((s) => `${s.label}: ${s.points.at(-1)?.value ?? "—"}${unit}`).join(", ");
  const fmt = (d: string) => `${d.slice(8, 10)}/${d.slice(5, 7)}`;
  return (
    <figure className="trend">
      <figcaption className="small"><strong>{title}</strong></figcaption>
      <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={`${title}. Último día: ${last}.`}>
        {[0, 0.5, 1].map((f) => (
          <g key={f}>
            <line x1={pad.l} x2={width - pad.r} y1={y(max * f)} y2={y(max * f)} className="trend-grid" />
            <text x={pad.l - 4} y={y(max * f) + 4} textAnchor="end" className="trend-label">{Math.round(max * f)}</text>
          </g>
        ))}
        <text x={pad.l} y={height - 4} className="trend-label">{fmt(days[0])}</text>
        <text x={width - pad.r} y={height - 4} textAnchor="end" className="trend-label">{fmt(days[days.length - 1])}</text>
        <defs>
          {series.map((s, i) => (
            <linearGradient key={s.label} id={`${uid}-${i}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" style={{ stopColor: s.color }} stopOpacity="0.28" />
              <stop offset="1" style={{ stopColor: s.color }} stopOpacity="0" />
            </linearGradient>
          ))}
        </defs>
        {series.map((s, i) => {
          if (s.points.length === 0) return null;
          const line = s.points.map((p) => `${x(p.day)},${y(p.value)}`).join(" ");
          const first = s.points[0];
          const last = s.points[s.points.length - 1];
          const base = height - pad.b;
          return (
            <g key={s.label}>
              <path className="trend-area" fill={`url(#${uid}-${i})`} d={`M${x(first.day)},${base} L${line.split(" ").join(" L")} L${x(last.day)},${base} Z`} />
              <polyline fill="none" stroke={s.color} strokeWidth={2} strokeLinejoin="round" points={line} />
              <circle className="trend-halo" cx={x(last.day)} cy={y(last.value)} r={7} fill={s.color} opacity={0.2} />
              <circle className="trend-end" cx={x(last.day)} cy={y(last.value)} r={3.5} fill={s.color} />
            </g>
          );
        })}
      </svg>
      {series.length > 1 && (
        <ul className="trend-legend small">
          {series.map((s) => <li key={s.label}><span style={{ background: s.color }} />{s.label}</li>)}
        </ul>
      )}
    </figure>
  );
}
