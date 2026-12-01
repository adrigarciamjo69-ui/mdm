import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import SignaturePad from "./SignaturePad";

class FakePointerEvent extends MouseEvent {
  pointerId: number;
  constructor(type: string, init: MouseEventInit & { pointerId?: number } = {}) {
    super(type, { bubbles: true, cancelable: true, ...init });
    this.pointerId = init.pointerId ?? 1;
  }
}

function fakeContext() {
  return { clearRect: vi.fn(), beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), stroke: vi.fn(), lineWidth: 0, lineCap: "", lineJoin: "", strokeStyle: "" };
}

beforeEach(() => {
  vi.stubGlobal("PointerEvent", FakePointerEvent);
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(fakeContext() as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toDataURL").mockReturnValue("data:image/png;base64,AAAA");
  HTMLElement.prototype.setPointerCapture = vi.fn();
  HTMLElement.prototype.releasePointerCapture = vi.fn();
});
afterEach(() => vi.unstubAllGlobals());

function draw(canvas: Element) {
  fireEvent.pointerDown(canvas, { clientX: 10, clientY: 10 });
  fireEvent.pointerMove(canvas, { clientX: 40, clientY: 30 });
  fireEvent.pointerUp(canvas, { clientX: 40, clientY: 30 });
}

describe("SignaturePad", () => {
  it("está vacío al principio: onChange recibe null al borrar y no hay firma hasta dibujar", async () => {
    const onChange = vi.fn();
    render(<SignaturePad label="Firma del receptor" onChange={onChange} />);
    expect(screen.getByRole("group", { name: "Firma del receptor" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Borrar" })).toBeDisabled();
    expect(onChange).not.toHaveBeenCalled();
  });

  it("dibujar entrega un PNG y Borrar vuelve a null", async () => {
    const onChange = vi.fn();
    const { container } = render(<SignaturePad label="Firma" onChange={onChange} />);
    draw(container.querySelector("canvas")!);
    expect(onChange).toHaveBeenLastCalledWith("data:image/png;base64,AAAA");
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Borrar" }));
    expect(onChange).toHaveBeenLastCalledWith(null);
    expect(screen.getByRole("button", { name: "Borrar" })).toBeDisabled();
  });

  it("un simple toque sin movimiento no cuenta como firma", () => {
    const onChange = vi.fn();
    const { container } = render(<SignaturePad label="Firma" onChange={onChange} />);
    const c = container.querySelector("canvas")!;
    fireEvent.pointerDown(c, { clientX: 5, clientY: 5 });
    fireEvent.pointerUp(c, { clientX: 5, clientY: 5 });
    expect(onChange).not.toHaveBeenCalledWith(expect.stringContaining("data:image"));
  });
});
