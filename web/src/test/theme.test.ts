import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const css = readFileSync(resolve(__dirname, "../styles.css"), "utf8");

/** Variables de un bloque `:root { ... }` que empieza en `start`. */
function vars(from: number): Record<string, string> {
  const open = css.indexOf("{", from);
  const close = css.indexOf("}", open);
  const out: Record<string, string> = {};
  for (const m of css.slice(open + 1, close).matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)) out[m[1]] = m[2].trim();
  return out;
}

const light = vars(css.indexOf(":root"));
const darkAt = css.indexOf("prefers-color-scheme: dark");
const dark = { ...light, ...vars(css.indexOf(":root", darkAt)) };

function lum(hex: string): number {
  let h = hex.replace("#", "");
  if (h.length === 3) h = [...h].map((c) => c + c).join("");
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255)
    .map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
export function contrast(a: string, b: string): number {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

describe.each([["claro", light], ["oscuro", dark]] as const)("tema %s", (_name, t) => {
  it("define los tokens nuevos de la identidad", () => {
    for (const k of ["--accent-2", "--glow", "--display", "--surface-2", "--on-accent"]) expect(t[k], k).toBeTruthy();
  });
  it("la tinta y el texto apagado se leen sobre fondo y superficie", () => {
    expect(contrast(t["--ink"], t["--paper"])).toBeGreaterThanOrEqual(7);
    expect(contrast(t["--steel"], t["--surface"])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(t["--steel"], t["--paper"])).toBeGreaterThanOrEqual(4.5);
  });
  it("el acento sirve como texto y como fondo de botón", () => {
    expect(contrast(t["--accent"], t["--paper"])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(t["--accent"], t["--surface"])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(t["--accent-ink"], t["--accent"])).toBeGreaterThanOrEqual(4.5);
  });
  it.each(["ok", "warn", "bad", "idle"])("el estado %s se lee sobre su fondo suave y sobre la superficie", (s) => {
    expect(contrast(t[`--${s}`], t[`--${s}-soft`])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(t[`--${s}`], t["--surface"])).toBeGreaterThanOrEqual(4.5);
  });
});

describe("composición", () => {
  it("el contenido principal no se queda en una columna estrecha en pantallas anchas", () => {
    const rule = css.match(/^\.content\s*\{([^}]*)\}/m)?.[1] ?? "";
    const cap = rule.match(/max-width:\s*([\d.]+)rem/);
    expect(rule).not.toBe("");
    expect(cap === null || parseFloat(cap[1]) >= 110).toBe(true);
  });
});

describe("recursos", () => {
  it("no pide nada a internet", () => {
    expect(css).not.toMatch(/url\(\s*["']?https?:/);
    expect(css).not.toMatch(/@import\s+url/);
  });
});
