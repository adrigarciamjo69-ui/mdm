// Capturas de verificación visual de la consola, en claro y oscuro, en pantalla ancha y de móvil.
// Uso: con `npm run dev` en marcha, `node scripts/screens.mjs [url] [carpeta]` (requiere `playwright`).
import { createRequire } from "node:module";
import { execSync } from "node:child_process";
import { mkdirSync } from "node:fs";

// Playwright no es dependencia del proyecto: se usa el que haya instalado, local o global.
const require = createRequire(import.meta.url);
let pw;
try { pw = require("playwright"); } catch { pw = require(execSync("npm root -g").toString().trim() + "/playwright"); }
const { chromium } = pw;

const base = process.argv[2] ?? "http://localhost:5173";
const out = process.argv[3] ?? "screens";
mkdirSync(out, { recursive: true });

const day = (i) => new Date(Date.UTC(2026, 8, 1 + i)).toISOString().slice(0, 10);
const series = (f) => Array.from({ length: 90 }, (_, i) => ({ day: day(i), value: f(i) }));
const asset = (i) => ({
  id: `a${i}`, device_id: i % 3 ? `d${i}` : null, origin: i % 3 ? "agent" : "manual", category_id: "c1", category: i % 2 ? "Portátil" : "Monitor", category_auto: false,
  name: i === 2 ? "ELT-MADRID-PLANTA-2-PUESTO-DIRECCION-FINANCIERA-0142" : `ELT-MAD-${String(100 + i).padStart(4, "0")}`,
  brand: "Lenovo", model: "ThinkPad T14", serial: i === 2 ? "PF3K9XPF3K9XPF3K9XPF3K9X" : `PF3K${i}X`, asset_tag: `EL-${i}`, status: i % 4 ? "en_uso" : "en_almacen",
  owner: i % 2 ? { id: "u1", display_name: "Ana García", email: "ana.garcia@electrans.es" } : null, department: "Finanzas", location: "Planta 2",
  price: 1200, purchase_date: "2026-01-15", warranty_until: "", purchase_order: "", supplier: "", notes: "", deleted_at: null, deleted_reason: "",
  created_at: "2026-11-01T08:00:00Z", updated_at: "2026-11-01T08:00:00Z", device: null, owner_locked: false, department_locked: false,
});
const summary = {
  total: 412, by_status: { online: 371, offline: 29, inactive: 6, revoked: 6 }, by_platform: { windows: 301, linux: 101, android: 10 },
  os_versions: [{ platform: "windows", os_name: "Windows 11 Pro", os_version: "10.0.26100", count: 214 }, { platform: "linux", os_name: "Ubuntu", os_version: "24.04", count: 87 }],
  low_disk: 9, unencrypted: 16, stale: 6, security_updates_pending: 38, deployment_failures: 2,
  compliance: { compliant: 387, noncompliant: 19, unknown: 6 },
  recent_enrollments: [1, 2, 3].map((i) => ({ id: `d${i}`, hostname: `PC-NUEVO-0${i}`, os_name: "Windows 11 Pro", os_version: "23H2", status: "online", enrolled_at: "2026-11-28T09:00:00Z" })),
};
const replies = (path, authed) => {
  if (path === "/auth/me") return authed ? [200, { id: "a1", email: "agarcia@electrans.es", role: "admin", csrf_token: "x" }] : [401, { error: { code: "unauthorized", message: "x" } }];
  if (path === "/summary") return [200, summary];
  if (path === "/me/preferences") return [200, { summary_sections: [] }];
  if (path === "/alerts/counts") return [200, { critical: 2, warning: 4, info: 1 }];
  if (path === "/alerts") return [200, { items: [{ id: 1, title: "Disco casi lleno en ELT-MAD-0142", severity: "critical", opened_at: "2026-11-30T08:00:00Z" }, { id: 2, title: "Parche KB5044284 fallido en 3 equipos", severity: "warning", opened_at: "2026-11-30T07:00:00Z" }] }];
  if (path === "/metrics") return [200, { "devices.online": series((i) => 340 + (i % 30)), "devices.offline": series((i) => 40 - (i % 20)), "compliance.percent": series((i) => 88 + i / 15), "patches.security_pending": series((i) => 60 - i / 4), "alerts.open.critical": series((i) => 6 - (i % 5)) }];
  if (path === "/assets") return [200, { items: Array.from({ length: 12 }, (_, i) => asset(i)), total: 12, page: 1, per_page: 50 }];
  if (path === "/asset-categories" || path === "/groups" || path === "/assets/departments" || path === "/policies") return [200, []];
  return [200, {}];
};

const shots = [
  { name: "login", path: "/login", authed: false },
  { name: "resumen", path: "/", authed: true },
  { name: "inventario", path: "/inventario", authed: true },
  { name: "politicas-vacio", path: "/politicas", authed: true },
];
const browser = await chromium.launch();
for (const scheme of ["light", "dark"]) {
  for (const [label, viewport] of [["ancho", { width: 1360, height: 900 }], ["movil", { width: 390, height: 800 }]]) {
    const ctx = await browser.newContext({ viewport, colorScheme: scheme, deviceScaleFactor: 1, reducedMotion: "reduce" });
    for (const s of shots) {
      const page = await ctx.newPage();
      await page.route("**/api/v1/**", (route) => {
        const path = new URL(route.request().url()).pathname.replace("/api/v1", "");
        const [status, body] = replies(path, s.authed);
        route.fulfill({ status, contentType: "application/json", body: JSON.stringify(body) });
      });
      await page.goto(base + s.path);
      await page.waitForTimeout(900);
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1);
      if (overflow) console.log(`DESBORDE horizontal: ${s.name} ${scheme} ${label}`);
      await page.screenshot({ path: `${out}/${s.name}-${scheme}-${label}.png`, fullPage: s.name !== "login" });
      await page.close();
    }
    await ctx.close();
  }
}
await browser.close();
console.log("listo");
