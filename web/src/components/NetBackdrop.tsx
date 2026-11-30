import { useEffect, useRef } from "react";

interface Node { x: number; y: number; vx: number; vy: number }

/** Red de nodos decorativa para el fondo del inicio de sesión. */
export default function NetBackdrop() {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    const ctx = canvas?.getContext("2d");
    if (!canvas || !ctx) return;
    const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
    let nodes: Node[] = [];
    let w = 0;
    let h = 0;
    let frame = 0;

    const color = () => getComputedStyle(canvas).getPropertyValue("--accent").trim() || "#2de2c8";

    function resize() {
      const box = (canvas!.parentElement ?? canvas!).getBoundingClientRect();
      const dpr = window.devicePixelRatio || 1;
      w = box.width;
      h = box.height;
      canvas!.width = w * dpr;
      canvas!.height = h * dpr;
      ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
      nodes = Array.from({ length: Math.max(18, Math.round((w * h) / 17000)) }, () => ({
        x: Math.random() * w, y: Math.random() * h, vx: (Math.random() - 0.5) * 0.25, vy: (Math.random() - 0.5) * 0.25,
      }));
    }

    function draw(move: boolean) {
      const c = color();
      ctx!.clearRect(0, 0, w, h);
      for (const n of nodes) {
        if (move) {
          n.x += n.vx; n.y += n.vy;
          if (n.x < 0 || n.x > w) n.vx *= -1;
          if (n.y < 0 || n.y > h) n.vy *= -1;
        }
      }
      ctx!.strokeStyle = c;
      for (let i = 0; i < nodes.length; i++) {
        for (let j = i + 1; j < nodes.length; j++) {
          const d = Math.hypot(nodes[i].x - nodes[j].x, nodes[i].y - nodes[j].y);
          if (d < 150) {
            ctx!.globalAlpha = (1 - d / 150) * 0.35;
            ctx!.beginPath(); ctx!.moveTo(nodes[i].x, nodes[i].y); ctx!.lineTo(nodes[j].x, nodes[j].y); ctx!.stroke();
          }
        }
      }
      ctx!.globalAlpha = 0.9;
      ctx!.fillStyle = c;
      for (const n of nodes) { ctx!.beginPath(); ctx!.arc(n.x, n.y, 2, 0, Math.PI * 2); ctx!.fill(); }
      ctx!.globalAlpha = 1;
    }

    function tick() {
      draw(true);
      frame = requestAnimationFrame(tick);
    }

    resize();
    if (reduced) draw(false);
    else frame = requestAnimationFrame(tick);
    const onResize = () => { resize(); if (reduced) draw(false); };
    window.addEventListener("resize", onResize);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("resize", onResize);
    };
  }, []);

  return <canvas ref={ref} className="net-backdrop" aria-hidden="true" />;
}
