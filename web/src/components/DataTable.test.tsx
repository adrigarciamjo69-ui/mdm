import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import DataTable from "./DataTable";

describe("DataTable", () => {
  it("una columna sin ordenar con hideLabel solo anuncia su cabecera a lectores de pantalla", () => {
    render(<DataTable rowKey={(r: { id: string }) => r.id} rows={[{ id: "1" }]} columns={[
      { key: "select", label: "Seleccionar", hideLabel: true, render: () => <input type="checkbox" aria-label="Seleccionar fila" /> },
      { key: "name", label: "Nombre", render: (r) => r.id }]} />);
    const th = screen.getByRole("columnheader", { name: "Seleccionar" });
    expect(th.querySelector(".visually-hidden")).not.toBeNull();
    expect(screen.getByRole("columnheader", { name: "Nombre" }).querySelector(".visually-hidden")).toBeNull();
  });
});
