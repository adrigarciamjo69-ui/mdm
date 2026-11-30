/** Medidor circular del cumplimiento del parque: arcos para cumplen, no cumplen y desconocido. */
const R = 50;
const C = 2 * Math.PI * R;
const pct = new Intl.NumberFormat("es-ES", { minimumFractionDigits: 1, maximumFractionDigits: 1 });

export default function ComplianceRing({ total, compliant, noncompliant, unknown }: { total: number; compliant: number; noncompliant: number; unknown: number }) {
  if (total <= 0) {
    return <div className="ring ring-empty"><span className="muted">Sin datos</span></div>;
  }
  const percent = pct.format((compliant / total) * 100) + " %";
  let offset = 0;
  const arcs = [
    { key: "compliant", value: compliant, color: "var(--ok)" },
    { key: "noncompliant", value: noncompliant, color: "var(--warn)" },
    { key: "unknown", value: unknown, color: "var(--idle)" },
  ].filter((a) => a.value > 0).map((a) => {
    const len = (a.value / total) * C;
    const el = (
      <circle key={a.key} className="ring-arc" cx="60" cy="60" r={R} fill="none" stroke={a.color} strokeWidth="10"
        strokeDasharray={`${len} ${C - len}`} strokeDashoffset={-offset} />
    );
    offset += len;
    return el;
  });
  return (
    <div className="ring">
      <svg viewBox="0 0 120 120" role="img" aria-label={`Cumplimiento: ${percent} de ${total} equipos`}>
        <circle className="ring-track" cx="60" cy="60" r={R} fill="none" stroke="var(--line)" strokeWidth="10" />
        <g transform="rotate(-90 60 60)">{arcs}</g>
      </svg>
      <div className="ring-num" aria-hidden="true">
        <b>{percent}</b>
        <span>{`${compliant} / ${total}`}</span>
      </div>
    </div>
  );
}
