import { useState } from "react";
import { useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import SignaturePad from "../components/SignaturePad";

interface SignInfo {
  number: string;
  type: string;
  recipient_name: string;
  responsible: string;
  expires_at: string;
}

class GoneError extends Error {}

/** Los endpoints públicos viven en /api/sign y no usan la sesión: fetch directo, sin api(). */
async function readError(res: Response): Promise<string> {
  try {
    const j = await res.json();
    return j?.error?.message || "No se ha podido completar la operación.";
  } catch {
    return "No se ha podido completar la operación.";
  }
}

/** Página pública (sin sesión) en la que el receptor lee el acta y la firma. */
export default function Sign() {
  const { token = "" } = useParams();
  const base = `/api/sign/${encodeURIComponent(token)}`;
  const [signature, setSignature] = useState<string | null>(null);
  const [consent, setConsent] = useState(false);
  const [dni, setDni] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [state, setState] = useState<"form" | "done" | "gone">("form");

  const info = useQuery({
    queryKey: ["public-sign", token],
    retry: false,
    refetchOnWindowFocus: false,
    queryFn: async (): Promise<SignInfo> => {
      const res = await fetch(base, { headers: { Accept: "application/json" } });
      if (res.status === 410 || res.status === 404) throw new GoneError();
      if (!res.ok) throw new Error(await readError(res));
      return res.json();
    },
  });

  async function submit() {
    if (!signature || !consent || !dni.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const res = await fetch(base, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ signature_png: signature, consent: true, dni: dni.trim() }),
      });
      if (res.status === 410) { setState("gone"); return; }
      if (!res.ok) { setError(await readError(res)); return; }
      setState("done");
    } catch {
      setError("No se ha podido enviar la firma. Comprueba la conexión e inténtalo de nuevo.");
    } finally {
      setBusy(false);
    }
  }

  const gone = state === "gone" || info.error instanceof GoneError;

  return (
    <main className="sign-page">
      <header className="sign-head">
        <span className="brand-name">MDM</span>
      </header>
      {info.isPending && <p className="muted">Cargando…</p>}
      {gone && (
        <section className="sign-card">
          <h1>Este enlace ya no es válido</h1>
          <p>El enlace ha caducado, ya se ha usado o la petición se ha anulado. Si crees que es un error, pide un enlace nuevo a quien te entregó el material.</p>
        </section>
      )}
      {!gone && info.isError && (
        <section className="sign-card">
          <h1>No se ha podido cargar el acta</h1>
          <p>{info.error instanceof Error ? info.error.message : "Inténtalo de nuevo más tarde."}</p>
        </section>
      )}
      {!gone && info.data && state === "done" && (
        <section className="sign-card">
          <h1>Gracias, el acta queda firmada</h1>
          <p>Recibirás una copia por correo con el documento firmado por ambas partes. Ya puedes cerrar esta página.</p>
        </section>
      )}
      {!gone && info.data && state === "form" && (
        <section className="sign-card">
          <h1>Firma del acta {info.data.number}</h1>
          <p className="muted">
            Para {info.data.recipient_name} · responsable: {info.data.responsible} · el enlace caduca el{" "}
            {new Date(info.data.expires_at).toLocaleDateString("es-ES")}
          </p>
          <iframe className="sign-doc" title="Documento a firmar" src={`${base}/document`} />
          <p><a href={`${base}/document`} target="_blank" rel="noreferrer">Abrir el documento en una pestaña nueva</a></p>
          <label className="check">
            <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} />
            <span>He leído el documento y estoy de acuerdo con su contenido</span>
          </label>
          <label className="field">
            <span>DNI o NIE</span>
            <input value={dni} onChange={(e) => setDni(e.target.value)} autoComplete="off" autoCapitalize="characters" spellCheck={false} placeholder="12345678Z" />
          </label>
          <SignaturePad label="Tu firma" onChange={setSignature} />
          {error && <p className="form-error" role="alert">{error}</p>}
          <button className="btn btn-primary btn-block" disabled={busy || !consent || !signature || !dni.trim()} onClick={submit}>Firmar</button>
        </section>
      )}
    </main>
  );
}
