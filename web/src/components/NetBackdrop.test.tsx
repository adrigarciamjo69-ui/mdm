import { afterEach, describe, expect, it, vi } from "vitest";
import { render } from "@testing-library/react";
import NetBackdrop from "./NetBackdrop";

function fakeContext() {
  return { clearRect: vi.fn(), beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), stroke: vi.fn(), arc: vi.fn(), fill: vi.fn(), setTransform: vi.fn(),
    globalAlpha: 1, strokeStyle: "", fillStyle: "" };
}
function setup(reduced: boolean) {
  const ctx = fakeContext();
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(ctx as unknown as CanvasRenderingContext2D);
  vi.stubGlobal("matchMedia", (q: string) => ({ matches: reduced && q.includes("reduce"), media: q, addEventListener() {}, removeEventListener() {} }));
  const raf = vi.spyOn(window, "requestAnimationFrame").mockImplementation(() => 7);
  const caf = vi.spyOn(window, "cancelAnimationFrame").mockImplementation(() => {});
  return { ctx, raf, caf };
}
afterEach(() => vi.unstubAllGlobals());

describe("NetBackdrop", () => {
  it("es decorativo para los lectores de pantalla", () => {
    setup(false);
    const { container } = render(<NetBackdrop />);
    expect(container.querySelector("canvas")?.getAttribute("aria-hidden")).toBe("true");
  });

  it("con movimiento reducido pinta un solo fotograma y no anima", () => {
    const { ctx, raf } = setup(true);
    render(<NetBackdrop />);
    expect(ctx.clearRect).toHaveBeenCalledTimes(1);
    expect(raf).not.toHaveBeenCalled();
  });

  it("con movimiento normal anima y cancela la animación al desmontarse", () => {
    const { raf, caf } = setup(false);
    const { unmount } = render(<NetBackdrop />);
    expect(raf).toHaveBeenCalled();
    unmount();
    expect(caf).toHaveBeenCalledWith(7);
  });

  it("no falla si el navegador no ofrece contexto 2D", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    expect(() => render(<NetBackdrop />)).not.toThrow();
  });
});
