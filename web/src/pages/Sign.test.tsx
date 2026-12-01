import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "../test/mockApi";
import { renderApp } from "../test/render";

const PIXEL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==";
const info = { number: "ENT-2026-0001", type: "entrega", recipient_name: "Ana Pérez", responsible: "it@electrans.es", expires_at: "2026-12-08T10:00:00Z" };
const GONE = { status: 410, body: { error: { code: "gone", message: "Este enlace ya no es válido." } } };
const anon = { "GET /auth/me": { status: 401, body: { error: { code: "unauthorized", message: "Inicia sesión." } } } };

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

const DNI_LABEL = /DNI o NIE/;
const sign = (c: Element) => {
  fireEvent.pointerDown(c, { clientX: 10, clientY: 10 });
  fireEvent.pointerMove(c, { clientX: 60, clientY: 30 });
  fireEvent.pointerUp(c, { clientX: 60, clientY: 30 });
};

describe("Página pública de firma", () => {
  it("con un enlace válido muestra el acta y el documento, sin necesidad de sesión", async () => {
    mockApi({ ...anon, "GET /api/sign/TOK": { body: info } });
    renderApp("/firmar/TOK");
    expect(await screen.findByRole("heading", { name: /ENT-2026-0001/ })).toBeInTheDocument();
    expect(screen.getByText(/Ana Pérez/)).toBeInTheDocument();
    expect(screen.getByTitle("Documento a firmar")).toHaveAttribute("src", "/api/sign/TOK/document");
    expect(screen.getByRole("link", { name: "Abrir el documento en una pestaña nueva" })).toHaveAttribute("href", "/api/sign/TOK/document");
    expect(screen.queryByRole("link", { name: "Iniciar sesión" })).toBeNull();
  });

  it("«Firmar» sigue deshabilitado hasta marcar la conformidad y firmar", async () => {
    mockApi({ ...anon, "GET /api/sign/TOK": { body: info } });
    const { container } = renderApp("/firmar/TOK");
    const user = userEvent.setup();
    const btn = await screen.findByRole("button", { name: "Firmar" });
    expect(btn).toBeDisabled();
    await user.click(screen.getByLabelText("He leído el documento y estoy de acuerdo con su contenido"));
    sign(container.querySelector("canvas")!);
    expect(btn).toBeDisabled(); // falta el DNI
    await user.type(screen.getByLabelText(DNI_LABEL), "12345678z");
    expect(btn).toBeEnabled();
  });

  it("al firmar envía la firma y la conformidad y da las gracias", async () => {
    const calls = mockApi({ ...anon, "GET /api/sign/TOK": { body: info }, "POST /api/sign/TOK": { body: { signed_at: "2026-12-01T10:00:00Z" } } });
    const { container } = renderApp("/firmar/TOK");
    const user = userEvent.setup();
    await user.click(await screen.findByLabelText("He leído el documento y estoy de acuerdo con su contenido"));
    sign(container.querySelector("canvas")!);
    await user.type(screen.getByLabelText(DNI_LABEL), "12345678z");
    await user.click(screen.getByRole("button", { name: "Firmar" }));
    await waitFor(() => expect(calls.find((c) => c.method === "POST")?.body).toEqual({ signature_png: PIXEL, consent: true, dni: "12345678z" }));
    expect(await screen.findByRole("heading", { name: /el acta queda firmada/i })).toBeInTheDocument();
    expect(screen.getByText(/recibirás una copia por correo/i)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Firmar" })).toBeNull();
  });

  it("un enlace caducado, usado o inventado lo dice sin dar más datos", async () => {
    mockApi({ ...anon, "GET /api/sign/TOK": GONE });
    renderApp("/firmar/TOK");
    expect(await screen.findByRole("heading", { name: "Este enlace ya no es válido" })).toBeInTheDocument();
    expect(screen.queryByTitle("Documento a firmar")).toBeNull();
  });

  it("si el enlace caduca mientras se firma, avisa en vez de quedarse colgado", async () => {
    mockApi({ ...anon, "GET /api/sign/TOK": { body: info }, "POST /api/sign/TOK": GONE });
    const { container } = renderApp("/firmar/TOK");
    const user = userEvent.setup();
    await user.click(await screen.findByLabelText("He leído el documento y estoy de acuerdo con su contenido"));
    sign(container.querySelector("canvas")!);
    await user.type(screen.getByLabelText(DNI_LABEL), "12345678z");
    await user.click(screen.getByRole("button", { name: "Firmar" }));
    expect(await screen.findByRole("heading", { name: "Este enlace ya no es válido" })).toBeInTheDocument();
  });

  it("una firma rechazada por el servidor muestra el motivo y deja reintentar", async () => {
    mockApi({ ...anon, "GET /api/sign/TOK": { body: info },
      "POST /api/sign/TOK": { status: 400, body: { error: { code: "invalid_request", message: "La firma está en blanco. Vuelve a firmar." } } } });
    const { container } = renderApp("/firmar/TOK");
    const user = userEvent.setup();
    await user.click(await screen.findByLabelText("He leído el documento y estoy de acuerdo con su contenido"));
    sign(container.querySelector("canvas")!);
    await user.type(screen.getByLabelText(DNI_LABEL), "12345678z");
    await user.click(screen.getByRole("button", { name: "Firmar" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("La firma está en blanco");
    expect(screen.getByRole("button", { name: "Firmar" })).toBeEnabled();
  });
});
