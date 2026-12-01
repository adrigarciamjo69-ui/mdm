import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "../test/mockApi";
import { renderApp } from "../test/render";
import { me } from "../test/fixtures";
import type { Delivery } from "../api/types";

const PIXEL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==";
const settings = { company: "Electrans S.A.", nif: "", address1: "", address2: "", phone: "", web: "", email: "", city: "Barcelona", logo: "",
  colors: { entrega: { primary: "#1c3ca8", footer: "#0f172a" }, devolucion: { primary: "#b45309", footer: "#0f172a" } },
  clauses: { entrega: ["Cláusula."], devolucion: ["Cláusula."] } };
const delivery: Delivery = {
  id: "d1", number: "ENT-2026-0001", type: "entrega", status: "confirmada",
  user: { id: "u1", name: "Ana Pérez", email: "ana@electrans.es", department: "TIC", job_title: "Técnica", employee_id: "E-1" },
  recipient_dni: "12345678Z", date: "2026-11-24", responsible: "it@electrans.es", notes: "", cancel_reason: "", created_by: "it@electrans.es",
  created_at: "2026-11-24T08:00:00Z", confirmed_at: "2026-11-24T09:00:00Z",
  items: [{ id: "i1", asset_id: "a1", category: "Monitor", brand: "Dell", model: "P2422H", serial: "CN-0ABC", observations: "" }],
};
const sig = (over: Record<string, unknown> = {}) => ({ id: "s1", status: "pendiente", recipient_email: "ana@electrans.es", created_by: "it@electrans.es",
  created_at: "2026-11-24T10:00:00Z", expires_at: "2026-12-01T10:00:00Z", signed_at: null, signed: false, ...over });
const NOT_FOUND = { status: 404, body: { error: { code: "not_found", message: "Esta acta no tiene ninguna petición de firma." } } };
const base = (role: "admin" | "operator" | "readonly" = "operator") => ({
  "GET /auth/me": { body: me(role) }, "GET /alerts/counts": { body: {} }, "GET /delivery-settings": { body: settings }, "GET /deliveries/d1": { body: delivery },
});

class FakePointerEvent extends MouseEvent {
  pointerId = 1;
  constructor(type: string, init: MouseEventInit = {}) { super(type, { bubbles: true, cancelable: true, ...init }); }
}
beforeEach(() => {
  vi.stubGlobal("PointerEvent", FakePointerEvent);
  const ctx = { clearRect: vi.fn(), beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), stroke: vi.fn() };
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(ctx as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toDataURL").mockReturnValue(PIXEL);
  HTMLElement.prototype.setPointerCapture = vi.fn();
  HTMLElement.prototype.releasePointerCapture = vi.fn();
});
afterEach(() => vi.unstubAllGlobals());

function sign(canvas: Element) {
  fireEvent.pointerDown(canvas, { clientX: 10, clientY: 10 });
  fireEvent.pointerMove(canvas, { clientX: 50, clientY: 30 });
  fireEvent.pointerUp(canvas, { clientX: 50, clientY: 30 });
}

describe("Firma del acta", () => {
  it("sin petición ofrece «Pedir firma» y nada de una firmada", async () => {
    mockApi({ ...base(), "GET /deliveries/d1/signature": NOT_FOUND });
    renderApp("/actas/d1");
    expect(await screen.findByRole("button", { name: "Pedir firma" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Descargar firmado" })).toBeNull();
  });

  it("no aparece en un borrador", async () => {
    mockApi({ ...base(), "GET /deliveries/d1": { body: { ...delivery, status: "borrador", number: "" } }, "GET /deliveries/d1/signature": NOT_FOUND });
    renderApp("/actas/d1");
    await screen.findByRole("heading", { name: /borrador/ });
    expect(screen.queryByRole("button", { name: "Pedir firma" })).toBeNull();
  });

  it("el diálogo no deja enviar sin correo ni sin firma", async () => {
    mockApi({ ...base(), "GET /deliveries/d1/signature": NOT_FOUND });
    renderApp("/actas/d1");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Pedir firma" }));
    const dialog = screen.getByRole("dialog", { name: "Pedir la firma del acta" });
    const send = within(dialog).getByRole("button", { name: "Enviar" });
    expect(within(dialog).getByLabelText("Correo del receptor")).toHaveValue("ana@electrans.es");
    expect(send).toBeDisabled(); // falta la firma del técnico
    sign(dialog.querySelector("canvas")!);
    expect(send).toBeEnabled();
    await user.clear(within(dialog).getByLabelText("Correo del receptor"));
    expect(send).toBeDisabled();
  });

  it("al enviar sube el PDF, el correo y el recuadro, y muestra el enlace si el correo falla", async () => {
    let created = false;
    const calls = mockApi({ ...base(),
      "GET /deliveries/d1/signature": () => (created ? { body: sig() } : NOT_FOUND),
      "POST /deliveries/d1/signature-requests": () => { created = true; return { status: 201, body: { ...sig(), link: "https://mdm.ejemplo.es/firmar/TOKEN123", email_sent: false, email_error: "el correo no está configurado" } }; } });
    renderApp("/actas/d1");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Pedir firma" }));
    const dialog = screen.getByRole("dialog", { name: "Pedir la firma del acta" });
    sign(dialog.querySelector("canvas")!);
    await user.click(within(dialog).getByRole("button", { name: "Enviar" }));
    await waitFor(() => expect(calls.some((c) => c.method === "POST" && c.path === "/deliveries/d1/signature-requests")).toBe(true));
    const form = calls.find((c) => c.method === "POST")!.body as FormData;
    expect(form.get("email")).toBe("ana@electrans.es");
    expect((form.get("pdf") as File).type).toBe("application/pdf");
    const box = JSON.parse(String(form.get("box")));
    expect(box).toMatchObject({ page: 1 });
    expect(box.w).toBeGreaterThan(0);
    expect(await screen.findByText(/el correo no está configurado/)).toBeInTheDocument();
    expect(screen.getByText("https://mdm.ejemplo.es/firmar/TOKEN123")).toBeInTheDocument();
    expect(screen.getByText("Pendiente de firma")).toBeInTheDocument();
  });

  it("una petición firmada ofrece descargar el firmado y ya no pedir firma", async () => {
    mockApi({ ...base(), "GET /deliveries/d1/signature": { body: sig({ status: "firmada", signed: true, signed_at: "2026-11-25T09:00:00Z" }) } });
    renderApp("/actas/d1");
    const link = await screen.findByRole("link", { name: "Descargar firmado" });
    expect(link).toHaveAttribute("href", "/api/v1/deliveries/d1/signature/file");
    expect(screen.getByText("Firmada")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Pedir firma" })).toBeNull();
  });

  it("caducada o anulada permite pedirla de nuevo con «Reenviar»", async () => {
    const calls = mockApi({ ...base(), "GET /deliveries/d1/signature": { body: sig({ status: "caducada" }) },
      "POST /deliveries/d1/signature-requests/s1/resend": { status: 201, body: { ...sig(), link: "https://x/firmar/T", email_sent: true, email_error: "" } } });
    renderApp("/actas/d1");
    const user = userEvent.setup();
    expect(await screen.findByText("Caducada")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Reenviar" }));
    await waitFor(() => expect(calls.some((c) => c.path === "/deliveries/d1/signature-requests/s1/resend")).toBe(true));
  });

  it("anular pide confirmación", async () => {
    const calls = mockApi({ ...base(), "GET /deliveries/d1/signature": { body: sig() },
      "POST /deliveries/d1/signature-requests/s1/cancel": { body: sig({ status: "anulada" }) } });
    renderApp("/actas/d1");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Anular petición" }));
    expect(calls.some((c) => c.path.endsWith("/cancel"))).toBe(false);
    const dialog = screen.getByRole("dialog", { name: "Anular la petición de firma" });
    await user.click(within(dialog).getByRole("button", { name: "Anular petición" }));
    await waitFor(() => expect(calls.some((c) => c.path === "/deliveries/d1/signature-requests/s1/cancel")).toBe(true));
  });

  it("solo lectura ve el estado pero no tiene botones de acción", async () => {
    mockApi({ ...base("readonly"), "GET /deliveries/d1/signature": { body: sig() } });
    renderApp("/actas/d1");
    expect(await screen.findByText("Pendiente de firma")).toBeInTheDocument();
    for (const n of ["Pedir firma", "Reenviar", "Anular petición"]) expect(screen.queryByRole("button", { name: n })).toBeNull();
  });
});
