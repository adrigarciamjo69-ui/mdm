import { describe, expect, it } from "vitest";
import { buildDeliveryPdf, fillClause, layoutDeliveryPdf, pdfFileName, surnameFirst, type PdfRecord } from "./deliveryPdf";
import type { DeliverySettings } from "../api/types";

const settings: DeliverySettings = {
  company: "Electrans S.A.", nif: "A12345678", address1: "C/ Mayor 1", address2: "08001 Barcelona", phone: "930000000",
  web: "www.electrans.es", email: "tic@electrans.es", city: "Barcelona", logo: "",
  colors: { entrega: { primary: "#1c3ca8", footer: "#0f172a" }, devolucion: { primary: "#b45309", footer: "#0f172a" } },
  clauses: { entrega: ["El material es propiedad de {empresa}.", "Uso en {ciudad}."], devolucion: ["{trabajador} devuelve el material."] },
};
const record: PdfRecord = {
  number: "ENT-2026-0001", type: "entrega", date: "2026-11-24", responsible: "ana@electrans.es", recipient_dni: "12345678Z",
  user: { name: "Luis Gil Martín" },
  items: [{ asset_id: "a1", category: "Portátil", brand: "Lenovo", model: "T14", serial: "PF3K9X", observations: "Con cargador" }],
};

describe("PDF de las actas", () => {
  it("nombra el fichero con el número y el tipo", () => {
    expect(pdfFileName(record)).toBe("ENT-2026-0001_entrega.pdf");
    expect(pdfFileName({ ...record, number: "", type: "devolucion" })).toBe("BORRADOR_devolucion.pdf");
  });

  it("sustituye los marcadores de las cláusulas", () => {
    expect(fillClause("De {empresa} a {trabajador} en {ciudad}.", settings, "Gil Martín, Luis")).toBe("De Electrans S.A. a Gil Martín, Luis en Barcelona.");
    expect(surnameFirst("Luis Gil Martín")).toBe("Gil Martín, Luis");
    expect(surnameFirst("Luis")).toBe("Luis");
  });

  it("incluye la empresa, el trabajador, el material y las firmas", () => {
    const doc = buildDeliveryPdf(record, settings);
    const text = doc.output();
    for (const s of ["JUSTIFICANTE DE ENTREGA DE MATERIAL", "ENT-2026-0001", "Gil Martín, Luis", "Electrans S.A.", "PF3K9X", "Lenovo T14",
      "Con cargador", "El material es propiedad de Electrans S.A.", "DNI: 12345678Z", "A12345678", "Recibe el material EL TRABAJADOR"]) {
      expect(text).toContain(s);
    }
  });

  it("la devolución usa sus propios textos y un borrador lleva marca de agua", () => {
    const text = buildDeliveryPdf({ ...record, number: "", type: "devolucion" }, settings).output();
    expect(text).toContain("JUSTIFICANTE DE DEVOLUCI");
    expect(text).toContain("Gil Martín, Luis devuelve el material.");
    expect(text).toContain("BORRADOR");
  });
});

const PIXEL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==";

describe("PDF para firmar", () => {
  it("devuelve el recuadro del trabajador dentro de A4", () => {
    const { doc, workerBox: b } = layoutDeliveryPdf(record, settings);
    expect(b.page).toBe(1);
    expect(b.x).toBeGreaterThan(0);
    expect(b.w).toBeGreaterThan(20);
    expect(b.h).toBeGreaterThan(10);
    expect(b.x + b.w).toBeLessThanOrEqual(210);
    expect(b.y + b.h).toBeLessThanOrEqual(297);
    expect(b.caption_y).toBeGreaterThan(b.y + b.h - 1);
    expect(b.caption_y).toBeLessThanOrEqual(297);
    expect(doc.getNumberOfPages()).toBe(1);
  });

  it("con muchas líneas el recuadro cae en una página posterior, la última", () => {
    const items = Array.from({ length: 30 }, (_, i) => ({ asset_id: null, category: "Portátil", brand: "Lenovo", model: `T${i}`, serial: `S${i}`, observations: "x" }));
    const { doc, workerBox } = layoutDeliveryPdf({ ...record, items }, settings);
    expect(workerBox.page).toBeGreaterThan(1);
    expect(workerBox.page).toBe(doc.getNumberOfPages());
    expect(workerBox.y + workerBox.h).toBeLessThanOrEqual(297);
  });

  it("la firma de la empresa se dibuja como imagen y sin ella no hay imágenes", () => {
    expect(layoutDeliveryPdf(record, settings).doc.output()).not.toContain("/Subtype /Image");
    expect(layoutDeliveryPdf(record, settings, { companySignature: PIXEL }).doc.output()).toContain("/Subtype /Image");
  });

  it("buildDeliveryPdf sigue devolviendo el mismo documento", () => {
    expect(buildDeliveryPdf(record, settings).getNumberOfPages()).toBe(layoutDeliveryPdf(record, settings).doc.getNumberOfPages());
  });
});
