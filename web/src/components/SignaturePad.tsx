import { useRef, useState, type PointerEvent } from "react";

interface Props {
  label: string;
  /** Recibe el PNG (data URL) al terminar un trazo, o null cuando está vacío. */
  onChange(dataUrl: string | null): void;
}

const WIDTH = 600, HEIGHT = 220;

/** Lienzo para firmar con el dedo o el ratón. El PNG exportado es transparente. */
export default function SignaturePad({ label, onChange }: Props) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const last = useRef<{ x: number; y: number } | null>(null);
  const moved = useRef(false);
  const [hasInk, setHasInk] = useState(false);

  function point(e: PointerEvent<HTMLCanvasElement>) {
    const c = canvas.current!;
    const r = c.getBoundingClientRect();
    return { x: ((e.clientX - r.left) * WIDTH) / (r.width || WIDTH), y: ((e.clientY - r.top) * HEIGHT) / (r.height || HEIGHT) };
  }

  function down(e: PointerEvent<HTMLCanvasElement>) {
    e.currentTarget.setPointerCapture?.(e.pointerId);
    last.current = point(e);
    moved.current = false;
  }

  function move(e: PointerEvent<HTMLCanvasElement>) {
    if (!last.current) return;
    const ctx = canvas.current?.getContext("2d");
    if (!ctx) return;
    const p = point(e);
    ctx.lineWidth = 3;
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.strokeStyle = "#111827";
    ctx.beginPath();
    ctx.moveTo(last.current.x, last.current.y);
    ctx.lineTo(p.x, p.y);
    ctx.stroke();
    last.current = p;
    moved.current = true;
  }

  function up(e: PointerEvent<HTMLCanvasElement>) {
    if (!last.current) return;
    e.currentTarget.releasePointerCapture?.(e.pointerId);
    last.current = null;
    if (!moved.current) return; // un toque sin arrastrar no es una firma
    setHasInk(true);
    onChange(canvas.current!.toDataURL("image/png"));
  }

  function clear() {
    canvas.current?.getContext("2d")?.clearRect(0, 0, WIDTH, HEIGHT);
    setHasInk(false);
    onChange(null);
  }

  return (
    <div className="sig-pad" role="group" aria-label={label}>
      <canvas ref={canvas} width={WIDTH} height={HEIGHT} onPointerDown={down} onPointerMove={move} onPointerUp={up} onPointerCancel={up} />
      <div className="sig-pad-foot">
        <span className="muted small">{hasInk ? "Firma recogida" : "Firma aquí con el dedo o el ratón"}</span>
        <button type="button" className="btn btn-small" onClick={clear} disabled={!hasInk}>Borrar</button>
      </div>
    </div>
  );
}
