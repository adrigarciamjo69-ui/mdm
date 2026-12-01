import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../api/client";
import type { Delivery, DeliverySettings, SignatureCreated, SignatureRequest } from "../api/types";
import { useAuth } from "../auth/AuthContext";
import type { PdfRecord } from "../lib/deliveryPdf";
import { formatDateTime } from "../lib/format";
import ConfirmDialog from "./ConfirmDialog";
import CopyField from "./CopyField";
import SignaturePad from "./SignaturePad";

const STATE: Record<SignatureRequest["status"], { label: string; className: string }> = {
  pendiente: { label: "Pendiente de firma", className: "status status-inactive" },
  firmada: { label: "Firmada", className: "status status-online" },
  caducada: { label: "Caducada", className: "status status-offline" },
  anulada: { label: "Anulada", className: "status status-revoked" },
};

interface Props {
  delivery: Delivery;
  /** Datos para generar el PDF con el que se pide la firma. */
  pdfRecord: PdfRecord;
  settings: DeliverySettings | undefined;
}

/** Firma electrónica del acta: pedirla al receptor, seguirla y descargar el PDF firmado. */
export default function SignatureBlock({ delivery, pdfRecord, settings }: Props) {
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const id = delivery.id;
  const key = ["delivery-signature", id];
  const sig = useQuery({
    queryKey: key,
    queryFn: async () => {
      try {
        return await api<SignatureRequest>("GET", `/deliveries/${id}/signature`);
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null;
        throw e;
      }
    },
  });
  const [dialog, setDialog] = useState<"ask" | "cancel" | null>(null);
  const [email, setEmail] = useState(delivery.user.email);
  const [signature, setSignature] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [created, setCreated] = useState<SignatureCreated | null>(null);

  const s = sig.data;
  const operator = can("operator");
  const refresh = () => queryClient.invalidateQueries({ queryKey: key });

  function open() {
    setError("");
    setSignature(null);
    setEmail(delivery.user.email);
    setDialog("ask");
  }

  async function send() {
    if (!settings) return setError("Aún se están cargando los datos de la empresa para el PDF.");
    if (!signature) return;
    setBusy(true);
    setError("");
    try {
      // jsPDF pesa: se carga solo cuando hace falta.
      const { layoutDeliveryPdf } = await import("../lib/deliveryPdf");
      const { doc, workerBox } = layoutDeliveryPdf(pdfRecord, settings, { companySignature: signature });
      const form = new FormData();
      form.append("pdf", doc.output("blob"), "acta.pdf");
      form.append("email", email.trim());
      form.append("box", JSON.stringify(workerBox));
      setCreated(await api<SignatureCreated>("POST", `/deliveries/${id}/signature-requests`, form));
      setDialog(null);
      await refresh();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se ha podido pedir la firma.");
    } finally {
      setBusy(false);
    }
  }

  async function resend() {
    if (!s) return;
    setError("");
    try {
      setCreated(await api<SignatureCreated>("POST", `/deliveries/${id}/signature-requests/${s.id}/resend`));
      await refresh();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "No se ha podido reenviar la petición.");
    }
  }

  async function cancel() {
    if (!s) return;
    await api("POST", `/deliveries/${id}/signature-requests/${s.id}/cancel`);
    setDialog(null);
    setCreated(null);
    await refresh();
  }

  const fileHref = `/api/v1/deliveries/${id}/signature/file`;
  return (
    <section className="panel" aria-labelledby="sig-title">
      <h2 id="sig-title">Firma</h2>
      {sig.error ? (
        <p className="form-error" role="alert">No se ha podido cargar el estado de la firma.</p>
      ) : !sig.isSuccess ? (
        <p className="muted">Cargando…</p>
      ) : !s ? (
        <p className="muted">Todavía no se ha pedido la firma del receptor.</p>
      ) : (
        <p>
          <span className={STATE[s.status].className}>{STATE[s.status].label}</span>{" "}
          <span className="muted">
            {s.status === "firmada" && s.signed_at ? `Firmada el ${formatDateTime(s.signed_at)} · ${s.recipient_email}`
              : s.status === "pendiente" ? `Enviada a ${s.recipient_email} · caduca el ${formatDateTime(s.expires_at)}`
              : s.recipient_email}
          </span>
        </p>
      )}

      {created && !created.email_sent && (
        <div role="status" className="sig-notice">
          <p>La petición está creada, pero el correo no se ha podido enviar: {created.email_error}. Copia el enlace y mándaselo al receptor por otro medio.</p>
          <CopyField label="Enlace de firma" value={created.link} />
        </div>
      )}
      {error && <p className="form-error" role="alert">{error}</p>}

      <div className="dialog-actions" style={{ justifyContent: "flex-start", marginTop: "0.75rem" }}>
        {sig.isSuccess && !s && operator && <button className="btn btn-primary" onClick={open}>Pedir firma</button>}
        {s?.status === "pendiente" && <a className="btn" href={fileHref} target="_blank" rel="noreferrer">Ver documento</a>}
        {s?.status === "firmada" && <a className="btn btn-primary" href={fileHref}>Descargar firmado</a>}
        {(s?.status === "pendiente" || s?.status === "caducada" || s?.status === "anulada") && operator && <button className="btn" onClick={() => void resend()}>Reenviar</button>}
        {s?.status === "pendiente" && operator && <button className="btn btn-danger-outline" onClick={() => setDialog("cancel")}>Anular petición</button>}
      </div>

      {dialog === "ask" && (
        <div className="dialog-backdrop">
          <div className="confirm" role="dialog" aria-modal="true" aria-labelledby="ask-sig-title">
            <h2 id="ask-sig-title">Pedir la firma del acta</h2>
            <p>El receptor recibirá un enlace por correo para revisar y firmar este acta. Antes, firma tú en nombre de la empresa.</p>
            <label className="field"><span>Correo del receptor</span>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} maxLength={254} /></label>
            <SignaturePad label="Firma de la empresa" onChange={setSignature} />
            {error && <p className="form-error" role="alert">{error}</p>}
            <div className="dialog-actions">
              <button className="btn" onClick={() => setDialog(null)}>Cancelar</button>
              <button className="btn btn-primary" disabled={busy || !signature || !email.trim()} onClick={() => void send()}>Enviar</button>
            </div>
          </div>
        </div>
      )}
      {dialog === "cancel" && (
        <ConfirmDialog title="Anular la petición de firma" body="El enlace enviado dejará de funcionar. Podrás pedirla otra vez." confirmLabel="Anular petición" danger
          onConfirm={cancel} onCancel={() => setDialog(null)} />
      )}
    </section>
  );
}
