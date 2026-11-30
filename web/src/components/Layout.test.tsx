import { describe, expect, it } from "vitest";
import { screen, within } from "@testing-library/react";
import { mockApi } from "../test/mockApi";
import { renderApp } from "../test/render";

const meAs = (role: string) => ({ id: "a1", email: "ana@ejemplo.es", role, csrf_token: "csrf" });
const ADMIN_LINKS = [
  "Resumen", "Alertas", "Actividad", "Inventario", "Usuarios", "Licencias", "Doc. Entrega", "Grupos", "Políticas", "Software",
  "Despliegues", "Parches", "Scripts", "Automatizaciones", "Informes", "Inscripción", "Administradores", "Auditoría", "Avisos", "Android", "Ajustes",
];

describe("Layout", () => {
  it("agrupa los 21 enlaces del administrador en cuatro secciones", async () => {
    mockApi({ "GET /auth/me": { body: meAs("admin") }, "GET /groups": { body: [] }, "GET /alerts/counts": { body: {} } });
    renderApp("/grupos");
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    for (const name of ADMIN_LINKS) expect(within(nav).getByRole("link", { name: new RegExp(`^${name}`) })).toBeInTheDocument();
    expect(within(nav).getAllByRole("link")).toHaveLength(ADMIN_LINKS.length);
    for (const t of ["Vigilancia", "Parque", "Control", "Administración"]) expect(within(nav).getByRole("heading", { name: t })).toBeInTheDocument();
  });

  it("un rol de solo lectura no ve la sección Administración", async () => {
    mockApi({ "GET /auth/me": { body: meAs("readonly") }, "GET /groups": { body: [] }, "GET /alerts/counts": { body: {} } });
    renderApp("/grupos");
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    expect(within(nav).getByRole("heading", { name: "Control" })).toBeInTheDocument();
    expect(within(nav).queryByRole("heading", { name: "Administración" })).toBeNull();
  });

  it("el contador de alertas sigue siendo legible para lectores de pantalla", async () => {
    mockApi({ "GET /auth/me": { body: meAs("admin") }, "GET /groups": { body: [] }, "GET /alerts/counts": { body: { critical: 5, warning: 2 } } });
    renderApp("/grupos");
    const link = await screen.findByRole("link", { name: /^Alertas.*7.*sin resolver/ });
    expect(link).toBeInTheDocument();
  });

  it("los iconos del menú son decorativos", async () => {
    mockApi({ "GET /auth/me": { body: meAs("admin") }, "GET /groups": { body: [] }, "GET /alerts/counts": { body: {} } });
    renderApp("/grupos");
    const nav = await screen.findByRole("navigation", { name: "Principal" });
    const icons = nav.querySelectorAll("svg");
    expect(icons.length).toBe(ADMIN_LINKS.length);
    icons.forEach((i) => expect(i.getAttribute("aria-hidden")).toBe("true"));
  });
});
