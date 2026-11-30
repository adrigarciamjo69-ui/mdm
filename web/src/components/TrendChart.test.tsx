import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import TrendChart from "./TrendChart";

const pts = (v: number[]) => v.map((value, i) => ({ day: `2026-11-${String(i + 1).padStart(2, "0")}`, value }));

describe("TrendChart", () => {
  it("conserva la descripción accesible con el último valor de cada serie", () => {
    render(<TrendChart title="Cumplimiento (%)" unit=" %" series={[{ label: "Cumplen", color: "var(--accent)", points: pts([90, 92, 94]) }]} />);
    expect(screen.getByRole("img", { name: "Cumplimiento (%). Último día: Cumplen: 94 %." })).toBeInTheDocument();
  });

  it("destaca el último punto de cada serie y rellena el área bajo la línea", () => {
    const { container } = render(<TrendChart title="T" series={[
      { label: "A", color: "red", points: pts([1, 2, 3]) }, { label: "B", color: "blue", points: pts([3, 2, 1]) }]} />);
    expect(container.querySelectorAll("circle.trend-end")).toHaveLength(2);
    expect(container.querySelectorAll("path.trend-area")).toHaveLength(2);
  });

  it("sin datos explica que se toma una instantánea cada día", () => {
    render(<TrendChart title="Vacío" series={[{ label: "A", color: "red", points: [] }]} />);
    expect(screen.getByText(/aún no hay datos/)).toBeInTheDocument();
  });
});
