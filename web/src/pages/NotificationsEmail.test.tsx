import { describe, expect, it } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "../test/mockApi";
import { renderApp } from "../test/render";
import { me } from "../test/fixtures";

const base = { "GET /auth/me": { body: me() }, "GET /channels": { body: [] } };

describe("Correo: SMTP o Microsoft 365", () => {
  it("sin configurar ofrece las dos modalidades y empieza en SMTP", async () => {
    mockApi({ ...base, "GET /integrations/email": { body: { configured: false } } });
    renderApp("/integraciones/avisos");
    expect(await screen.findByRole("radio", { name: /SMTP estándar/ })).toBeChecked();
    expect(screen.getByRole("radio", { name: /Microsoft 365/ })).not.toBeChecked();
    expect(screen.getByLabelText("Servidor")).toBeInTheDocument();
    expect(screen.queryByLabelText(/Tenant ID/)).toBeNull();
  });

  it("Microsoft 365 pide tenant, client ID, secreto y remitente, y guarda en modo graph", async () => {
    const calls = mockApi({ ...base, "GET /integrations/email": { body: { configured: false } }, "PUT /integrations/email": { body: { configured: true } } });
    renderApp("/integraciones/avisos");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("radio", { name: /Microsoft 365/ }));
    expect(screen.queryByLabelText("Servidor")).toBeNull();
    expect(screen.getByText(/Mail\.Send/)).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Tenant ID/), "tid-1");
    await user.type(screen.getByLabelText(/Client ID/), "cid-1");
    await user.type(screen.getByLabelText(/Client secret/), "el-secreto");
    await user.type(screen.getByLabelText(/^Remitente \(buzón\)/), "noreply@electrans.es");
    await user.click(screen.getByRole("button", { name: "Guardar correo" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toMatchObject({
      mode: "graph", tenant_id: "tid-1", client_id: "cid-1", client_secret: "el-secreto", from_address: "noreply@electrans.es" }));
    expect(await screen.findByText("Configuración guardada.")).toBeInTheDocument();
  });

  it("al cargar una configuración Graph la muestra con el secreto enmascarado", async () => {
    mockApi({ ...base, "GET /integrations/email": { body: { configured: true, mode: "graph", tenant_id: "tid-9", client_id: "cid-9", has_client_secret: true,
      from_address: "noreply@electrans.es", from_name: "MDM", host: "smtp.old.es", port: 587, security: "starttls", has_password: false } } });
    renderApp("/integraciones/avisos");
    await waitFor(() => expect(screen.getByRole("radio", { name: /Microsoft 365/ })).toBeChecked());
    expect(screen.getByLabelText(/Tenant ID/)).toHaveValue("tid-9");
    expect(screen.getByLabelText(/Client secret/)).toHaveValue("********");
    expect(screen.getByRole("button", { name: "Enviar prueba" })).toBeInTheDocument();
  });

  it("al volver a SMTP no pierde lo escrito y guarda en modo smtp", async () => {
    const calls = mockApi({ ...base, "GET /integrations/email": { body: { configured: false } }, "PUT /integrations/email": { body: { configured: true } } });
    renderApp("/integraciones/avisos");
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Servidor"), "smtp.ejemplo.es");
    await user.click(screen.getByRole("radio", { name: /Microsoft 365/ }));
    await user.click(screen.getByRole("radio", { name: /SMTP estándar/ }));
    expect(screen.getByLabelText("Servidor")).toHaveValue("smtp.ejemplo.es");
    await user.type(screen.getByLabelText("Remitente"), "mdm@ejemplo.es");
    await user.click(screen.getByRole("button", { name: "Guardar correo" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toMatchObject({ mode: "smtp", host: "smtp.ejemplo.es" }));
  });
});
