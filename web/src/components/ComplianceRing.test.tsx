import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import ComplianceRing from "./ComplianceRing";

describe("ComplianceRing", () => {
  it("expone el porcentaje con una decimal y el desglose a lectores de pantalla", () => {
    render(<ComplianceRing total={412} compliant={387} noncompliant={19} unknown={6} />);
    expect(screen.getByRole("img", { name: "Cumplimiento: 93,9 % de 412 equipos" })).toBeInTheDocument();
    expect(screen.getByText("387 / 412")).toBeInTheDocument();
  });

  it("sin equipos muestra «Sin datos» y nunca NaN", () => {
    const { container } = render(<ComplianceRing total={0} compliant={0} noncompliant={0} unknown={0} />);
    expect(screen.getByText("Sin datos")).toBeInTheDocument();
    expect(container.innerHTML).not.toContain("NaN");
  });

  it("con todos los equipos conformes marca 100 % y dibuja un solo arco", () => {
    const { container } = render(<ComplianceRing total={10} compliant={10} noncompliant={0} unknown={0} />);
    expect(screen.getByText("100,0 %")).toBeInTheDocument();
    expect(container.querySelectorAll("circle.ring-arc")).toHaveLength(1);
  });
});
