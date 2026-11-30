# Firma electrónica de actas — Plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pedir desde un acta confirmada la firma del receptor por correo, y guardar el PDF firmado por ambas partes en el acta y en los activos.

**Architecture:** El navegador del técnico genera el PDF (con su firma) y lo sube; el servidor lo congela (SHA-256), el receptor lo ve y firma en una página pública con enlace de un solo uso, y el servidor estampa la firma en el recuadro con `pdfcpu`. El PDF final se registra como documento de los activos de las líneas y se envía por correo.

**Tech Stack:** Go (chi, pgx, goose), `github.com/pdfcpu/pdfcpu v0.9.1` (compatible con `go 1.23`; versiones posteriores exigen Go 1.26, no usarlas), React 18 + TypeScript + Vitest, jsPDF (ya existe).

**Spec:** `docs/superpowers/specs/2026-11-30-firma-actas-design.md`

## Global Constraints

- Interfaz y mensajes en español.
- Token: 32 bytes aleatorios, base64url; en BD solo `sha256` del token (hex). Enlace: `<PublicURL>/firmar/<token>`.
- Caducidad: 7 días (constante `signing.RequestTTL`). Límites: PDF ≤ 5 MB, firma PNG ≤ 200 KB.
- Estados: `pendiente`, `firmada`, `caducada`, `anulada`. Una sola `pendiente` por acta.
- Permisos: crear, anular y reenviar = `operate`; consultar y descargar = `read`.
- Respuestas públicas: token inexistente, caducado, usado o anulado responden igual (410, código `gone`, «Este enlace ya no es válido.»).
- Cabeceras públicas: `Cache-Control: no-store`; el PDF servido inline lleva `X-Frame-Options: SAMEORIGIN` (el resto del servidor sigue en `DENY`).
- Los ficheros referenciados por `signature_requests` no se pueden borrar en la limpieza de ficheros.
- Un test por comportamiento, TDD: primero rojo, luego verde, un commit por tarea. Suite de Go con `MDM_TEST_DATABASE_URL`; web con `npx vitest run`.

## Review Focus

- Enviar la firma dos veces con el mismo enlace (o a la vez): solo una gana, solo se crea un documento final. (Tarea 4)
- Enlace caducado justo en el límite y token inventado: misma respuesta genérica 410. (Tarea 4)
- Acta con la misma línea de activo repetida o con líneas sin activo: no duplica documentos ni falla. (Tarea 4)
- Acta larga cuyo recuadro de firma cae en la página 2: la firma se estampa en esa página. (Tareas 1 y 6)
- «Firma» que no es PNG, es enorme o está en blanco: se rechaza sin cerrar la petición. (Tarea 4)
- Limpieza de ficheros no borra los PDF de firmas pendientes ni firmadas. (Tarea 2)
- Correo sin configurar o caído al pedir la firma: la petición se crea y el enlace se devuelve. (Tarea 3)

---

### Task 1: Estampado de la firma en el PDF

**Files:**
- Create: `internal/server/signing/stamp.go`, `internal/server/signing/stamp_test.go`, `internal/server/signing/testdata/acta.pdf` (A4 de 2 páginas, escrito a mano o generado; sin datos reales)
- Modify: `go.mod`, `go.sum` (`go get github.com/pdfcpu/pdfcpu@v0.9.1`, y comprobar que `go 1.23` se mantiene)

**Interfaces:**
- Produces:
  - `type Box struct { Page int; X, Y, W, H, CaptionY float64 }` con etiquetas JSON `page,x,y,w,h,caption_y`. Milímetros, origen arriba a la izquierda, `Page` empieza en 1. `W,H` = área de la firma; `CaptionY` = línea base del texto de constancia.
  - `func (b Box) Valid() bool` (página ≥ 1, anchos y altos > 0, todo dentro de A4 210×297).
  - `func Stamp(pdf, sigPNG []byte, box Box, caption string) ([]byte, error)`: estampa la imagen escalada para caber en `W×H` (conserva proporción, centrada) y `caption` (una línea, 6 pt) en `X, CaptionY` de la página `box.Page`. Error si la página no existe o el PNG no decodifica.

- [ ] **Step 1: Test `TestStamp_PlacesImageOnRequestedPage`:** estampa un PNG sólido rojo de 200×80 px en `Box{Page: 2, X: 20, Y: 100, W: 80, H: 30, CaptionY: 134}`; comprueba que el resultado valida con `api.Validate`, tiene las mismas 2 páginas y que al rasterizar la página 2 (`pdftoppm -r 100 -f 2 -l 2 -png`) hay píxeles rojos dentro del rectángulo y ninguno en la página 1. Se omite con `t.Skip` si no existe `pdftoppm`.
- [ ] **Step 2: Test `TestStamp_Rejects`:** página 3 de un PDF de 2 → error; PNG inválido → error; `Box{}` → `Valid()` falso.
- [ ] **Step 3: Verifica que fallan** (`go test ./internal/server/signing`: no compila / falla).
- [ ] **Step 4: Implementa `Stamp`** con `api.AddImageWatermarks` y `api.AddTextWatermarks` de pdfcpu sobre la página elegida (`pos:bl` y `off` en puntos calculados desde el tamaño real de la página). La imagen sale por un fichero temporal.
- [ ] **Step 5: Verifica que pasan** y `go mod tidy` no sube la directiva `go`.
- [ ] **Step 6: Commit** `Firma: estampado de la firma en el PDF`.

### Task 2: Base de datos y almacén de peticiones de firma

**Files:**
- Create: `migrations/0025_firmas.sql`, `internal/server/store/signatures.go`, `internal/server/store/signatures_test.go`

**Interfaces:**
- Consumes: `store.File`, `SaveFile`, `AddAssetDocument`, `EnqueueJob`, `ErrNotFound`, `ErrConflict`.
- Produces (`package store`):
  - `type SignatureRequest struct { ID, DeliveryID uuid.UUID; RecipientEmail, Status, OriginalSHA256, FinalSHA256 string; SignerBox json.RawMessage; CreatedBy *uuid.UUID; CreatedByEmail string; CreatedAt, ExpiresAt time.Time; SignedAt *time.Time; SignerIP, SignerUserAgent string }`
  - `type NewSignature struct { DeliveryID uuid.UUID; Email, TokenHash, OriginalSHA256 string; OriginalFile File; Box json.RawMessage; CreatedBy uuid.UUID; Now time.Time; TTL time.Duration }`
  - `func (s *Store) CreateSignatureRequest(ctx, NewSignature) (SignatureRequest, error)`: guarda el fichero, inserta; `ErrConflict` si el acta no está confirmada o ya hay una pendiente.
  - `func (s *Store) LatestSignatureRequest(ctx, deliveryID uuid.UUID) (SignatureRequest, error)` (`ErrNotFound` si no hay).
  - `func (s *Store) SignatureByTokenHash(ctx, hash string) (SignatureRequest, error)`.
  - `func (s *Store) CancelSignatureRequest(ctx, deliveryID, id uuid.UUID) (SignatureRequest, error)`: solo `pendiente`; si no, `ErrConflict`.
  - `type SignInput struct { ID uuid.UUID; Now time.Time; IP, UserAgent string; SignaturePNG []byte; FinalFile File; FinalSHA256 string; Filename string }`
  - `func (s *Store) CompleteSignature(ctx, SignInput) (SignatureRequest, error)`: en una transacción bloquea la fila; si no está `pendiente` o `expires_at <= Now` → `ErrConflict`; la pasa a `firmada`, guarda el fichero final, añade un `asset_documents` por cada activo distinto de las líneas del acta (`uploaded_by` = quien pidió la firma) y encola la tarea `signature.copy` con `{request_id}`.
  - `func (s *Store) ExpireSignatureRequests(ctx, now time.Time) ([]SignatureRequest, error)`: pasa a `caducada` las pendientes vencidas y las devuelve.
- Tabla `signature_requests` según el diseño; índice único parcial `(delivery_id) WHERE status = 'pendiente'`; `ON DELETE CASCADE` desde `delivery_records`.
- `init()` en `signatures.go` que **añade** (con `+=`) a `unreferencedFilesQuery` dos `AND NOT EXISTS` sobre `original_sha256` y `final_sha256`.

- [ ] **Step 1: Tests** (`storetest.New`): `TestSignature_OnePendingPerDelivery` (segunda creación → `ErrConflict`; tras `Cancel` se puede crear otra), `TestSignature_RequiresConfirmedDelivery` (borrador → `ErrConflict`), `TestSignature_CompleteIsSingleUse` (segunda llamada a `CompleteSignature` → `ErrConflict`, y `ListAssetDocuments` del activo tiene exactamente 1 documento), `TestSignature_CompleteDedupesAssetsAndSkipsLinesWithoutAsset` (acta con el mismo activo dos veces y una línea sin activo → 1 documento y sin error), `TestSignature_CompleteRejectsExpired`, `TestSignature_Expire` (devuelve solo las vencidas), `TestSignature_FilesSurvivePurge` (con `UnreferencedFiles(ctx, now.Add(time.Hour))` no aparecen ni el original ni el final).
- [ ] **Step 2: Verifica que fallan.**
- [ ] **Step 3: Migración y métodos.** Reutiliza las funciones de acta existentes (`ConfirmHandover` en tests) para preparar datos.
- [ ] **Step 4: Verifica que pasan** (`go test ./internal/server/store`).
- [ ] **Step 5: Commit** `Firma: peticiones de firma en la base de datos`.

### Task 3: API de administración (pedir, consultar, anular, reenviar, descargar)

**Files:**
- Create: `internal/server/adminapi/signatures.go`, `internal/server/adminapi/signatures_test.go`
- Modify: `internal/server/adminapi/routes.go`, `internal/server/audit/audit.go` (`SignatureRequested="signature.requested"`, `SignatureSigned="signature.signed"`, `SignatureCancelled="signature.cancelled"`, `SignatureExpired="signature.expired"`, registradas en la lista), `web/src/lib/auditLabels.ts` (+ su test)

**Interfaces:**
- Consumes: `signing.Box`, `Store` de la tarea 2, `a.deliverer().SMTP(ctx)` y `notify.SendEmail`, `a.d.Files`, `a.d.PublicURL`.
- Produces: JSON `signatureJSON{ id, status, recipient_email, created_at, expires_at, signed_at, signed: bool, link (solo al crear o reenviar), email_sent bool, email_error string }`.
  - `POST /deliveries/{id}/signature-requests` (multipart: `pdf`, `email`, `box` JSON) → 201.
  - `GET /deliveries/{id}/signature` → 200 o 404 si no hay.
  - `POST /deliveries/{id}/signature-requests/{rid}/cancel` → 200; `…/{rid}/resend` → 201 (anula la anterior y crea otra reutilizando el PDF original ya guardado, sin volver a subirlo).
  - `GET /deliveries/{id}/signature/file` → PDF final si está firmada; si no, el original. `Content-Type: application/pdf`, inline, `X-Frame-Options: SAMEORIGIN`.

- [ ] **Step 1: Tests:** `TestSignatureRequest_CreateSendsLink` (con SMTP de prueba o sin él: ver abajo; 201, `link` empieza por `testPublicURL+"/firmar/"` y el token de 43 caracteres; el listado/GET no lo vuelve a mostrar), `TestSignatureRequest_WithoutSMTPStillCreates` (`email_sent:false` y `email_error` no vacío), `TestSignatureRequest_Validation` (acta en borrador 409; PDF sin `%PDF-` 400; PDF > 5 MB 413; correo inválido 400; recuadro inválido 400), `TestSignatureRequest_SecondPendingConflicts`, `TestSignatureRequest_CancelAndResend` (el enlace viejo deja de valer: `SignatureByTokenHash` → estado `anulada`), `TestSignatureRequest_Audit` (`signature.requested` con el correo, `signature.cancelled`), `TestSignatureRequest_Permissions` (solo lectura: 403 al crear/anular, 200 al consultar), `TestSignatureFile_Headers` (inline, SAMEORIGIN).
- [ ] **Step 2: Verifica que fallan.**
- [ ] **Step 3: Handlers.** Token con `crypto/rand`; hash `auth.HashSecret(token)`. El correo (asunto «Firma pendiente: acta <número>») lleva el enlace y la fecha de caducidad; su fallo no revierte la petición.
- [ ] **Step 4: Verifica que pasan** (`go test ./internal/server/adminapi ./internal/server/audit`).
- [ ] **Step 5: Commit** `Firma: API de peticiones de firma`.

### Task 4: API pública de firma

**Files:**
- Create: `internal/server/signing/public.go`, `internal/server/signing/public_test.go`, `internal/server/signing/copy.go`, `internal/server/signing/copy_test.go`

**Interfaces:**
- Consumes: `Stamp`, `Box`, store de la tarea 2, `ratelimit.Limiter`, `files.Store`, `audit.Logger`, `notify.Deliverer`.
- Produces:
  - `type PublicDeps struct { Store *store.Store; Files *files.Store; Audit *audit.Logger; Now func() time.Time; TrustProxy bool; Limiter *ratelimit.Limiter }` y `func NewPublic(PublicDeps) http.Handler` con `GET /{token}`, `GET /{token}/document`, `POST /{token}` (para montar en `/api/sign`).
  - `func CopyHandler(s *store.Store, d *notify.Deliverer, fs *files.Store) jobs.Handler` para la tarea `signature.copy`: envía el PDF final adjunto al receptor y al técnico que lo pidió.
  - `GET /{token}` → `{number, type, recipient_name, responsible, expires_at}`; `POST` recibe `{signature_png: "data:image/png;base64,…", consent: true}` y responde `{signed_at}`.
  - Constante `RequestTTL = 7 * 24 * time.Hour`.

- [ ] **Step 1: Tests** (con `storetest`, `files.New(t.TempDir(),0)` y el PDF de `testdata`): `TestPublic_GetAndDocument` (datos mínimos; documento `application/pdf` sin firmar), `TestPublic_GoneIsGeneric` (token inventado, caducado en el límite exacto `expires_at == now`, anulado y usado devuelven el mismo cuerpo 410), `TestPublic_SignHappyPath` (el PDF final tiene la misma huella de página y más contenido, el estado queda `firmada` con IP y navegador, `signature.signed` auditado, hay 1 documento por activo, se encola `signature.copy`), `TestPublic_SignTwiceOnlyOnce` (dos `POST` concurrentes: uno 200 y otro 410; 1 solo documento), `TestPublic_RejectsBadSignature` (no PNG, > 200 KB, PNG sin ningún píxel opaco, `consent:false` → 400 y el enlace sigue valiendo), `TestPublic_RateLimited` (tras el límite, 429), `TestCopyHandler_SendsBothParties` (servidor SMTP falso como en `notify_test.go`: 2 destinatarios, adjunto PDF).
- [ ] **Step 2: Verifica que fallan.**
- [ ] **Step 3: Implementa.** La constancia (`caption`) es `Firmado electrónicamente el dd/mm/aaaa hh:mm · IP x.x.x.x · huella <16 primeros hex>`. Si `CompleteSignature` devuelve `ErrConflict`, responder el 410 genérico.
- [ ] **Step 4: Verifica que pasan.**
- [ ] **Step 5: Commit** `Firma: página pública de firma y copia por correo`.

### Task 5: Montaje, caducidad y cabeceras

**Files:**
- Modify: `internal/server/app/app.go` (montar `signing.NewPublic` en `/api/sign` con su limitador, antes del `apiNotFound`; `X-Frame-Options: SAMEORIGIN` y `Cache-Control: no-store` para `/api/sign/…/document` y `/api/v1/deliveries/…/signature/file`), `internal/server/app/janitor.go` (tarea periódica `signature.expire` cada hora: `ExpireSignatureRequests` + auditar `signature.expired`; registrar `signature.copy` con `CopyHandler`), `internal/server/adminapi/adminapi.go` si hacen falta nuevas dependencias
- Test: `internal/server/app/signing_e2e_test.go`

- [ ] **Step 1: Test e2e `TestSigning_EndToEnd`** (patrón de `alerts_e2e_test.go`): inicia sesión, crea y confirma un acta con un activo, pide la firma con un PDF de `testdata`, abre `/api/sign/<token>/document` (cabecera `X-Frame-Options: SAMEORIGIN`), firma, comprueba que el activo tiene el documento `Acta-<número>-firmada.pdf` y que `GET /api/sign/<token>` ahora da 410. `TestSigning_ExpireJobMarksAndAudits`.
- [ ] **Step 2: Verifica que fallan.**
- [ ] **Step 3: Cableado** siguiendo los `Register…Jobs` existentes.
- [ ] **Step 4: Verifica** `go test ./...` (solo puede fallar el test ya conocido `TestManager_FirstScanThenDailyAtStableTime`) y `go vet ./...`.
- [ ] **Step 5: Commit** `Firma: montaje de rutas, caducidad y cabeceras`.

### Task 6: Consola — lienzo de firma y PDF con recuadro

**Files:**
- Create: `web/src/components/SignaturePad.tsx`, `web/src/components/SignaturePad.test.tsx`
- Modify: `web/src/lib/deliveryPdf.ts`, `web/src/lib/deliveryPdf.test.ts`

**Interfaces:**
- Produces:
  - `SignaturePad({ label, onChange }: { label: string; onChange(dataUrl: string | null): void })`: lienzo con puntero (ratón y táctil), botón «Borrar»; `onChange(null)` mientras esté vacío. Accesible: `role="group"` con el `label`.
  - `interface SignBox { page: number; x: number; y: number; w: number; h: number; caption_y: number }`.
  - `layoutDeliveryPdf(r: PdfRecord, s: DeliverySettings, opts?: { companySignature?: string }): { doc: jsPDF; workerBox: SignBox }`; `buildDeliveryPdf` sigue existiendo y devuelve `layoutDeliveryPdf(...).doc`. `opts.companySignature` (data URL PNG) se dibuja en el recuadro de la empresa. `workerBox` es el área de firma del trabajador (recuadro izquierdo, entre el nombre y la línea), en mm con origen arriba a la izquierda.

- [ ] **Step 1: Tests:** `layoutDeliveryPdf devuelve el recuadro del trabajador dentro de A4` (`page === 1`, `0 < x`, `x + w <= 210`, `y + h <= 297`, `w > 0`, `h > 0`); `con muchas líneas el recuadro cae en la página 2` (30 líneas → `page === 2`); `buildDeliveryPdf sigue generando el mismo número de páginas que antes`; `SignaturePad: vacío da null, dibujar da un PNG y Borrar vuelve a null` (con `getContext` y `toDataURL` simulados como en `NetBackdrop.test.tsx`).
- [ ] **Step 2: Verifica que fallan.**
- [ ] **Step 3: Implementa** reutilizando las variables de maquetación ya calculadas en la función (`y`, `bW`, `bH`, `lx`) para obtener `workerBox`.
- [ ] **Step 4: Verifica** `npx vitest run src/lib src/components` y `npx tsc --noEmit`.
- [ ] **Step 5: Commit** `Firma: lienzo de firma y recuadro del trabajador en el PDF`.

### Task 7: Consola — bloque «Firma» del acta

**Files:**
- Create: `web/src/components/SignatureBlock.tsx`, `web/src/components/SignatureBlock.test.tsx`
- Modify: `web/src/pages/Deliveries.tsx` (mostrar el bloque cuando `d.status === "confirmada"`), `web/src/api/types.ts`

**Interfaces:**
- Consumes: `SignaturePad`, `layoutDeliveryPdf`, endpoints de la tarea 3.
- Produces: `SignatureBlock({ delivery, pdfRecord, settings }: …)` con consulta `["delivery-signature", id]` a `GET /deliveries/{id}/signature` (404 = sin petición). Muestra chip de estado, y según el estado: «Pedir firma» (diálogo con correo, firma del técnico y «Enviar»), «Reenviar», «Anular petición» (con confirmación), «Ver documento» / «Descargar firmado». Tras crear, si `email_sent` es falso muestra el aviso con el motivo y el enlace en un campo copiable (`CopyField`). Solo operador/administrador ven las acciones.

- [ ] **Step 1: Tests (con `mockApi`):** sin petición ofrece «Pedir firma» y no ofrece nada de firmada; el diálogo no permite enviar con correo vacío ni sin firma; al enviar hace `POST /deliveries/d1/signature-requests` multipart con campos `pdf`, `email`, `box`; si la respuesta trae `email_sent:false` aparece el enlace; estado `firmada` muestra «Descargar firmado» y no «Pedir firma»; en lectura no hay botones de acción; «Anular» pide confirmación.
- [ ] **Step 2: Verifica que fallan.**
- [ ] **Step 3: Implementa;** el PDF se genera con `import("../lib/deliveryPdf")` dinámico y `doc.output("blob")`.
- [ ] **Step 4: Verifica** `npx vitest run` completo y `npx tsc --noEmit`.
- [ ] **Step 5: Commit** `Firma: bloque de firma en el acta`.

### Task 8: Consola — página pública `/firmar/:token`

**Files:**
- Create: `web/src/pages/Sign.tsx`, `web/src/pages/Sign.test.tsx`
- Modify: `web/src/App.tsx` (ruta fuera de `RequireAuth` y de `Layout`), estilos en `web/src/styles.css`

**Interfaces:**
- Consumes: `GET /api/sign/{token}`, `GET /api/sign/{token}/document`, `POST /api/sign/{token}`, `SignaturePad`.
- Produces: `Sign()`: pantalla mínima pensada para móvil con título y datos del acta, PDF en `<iframe title="Documento a firmar">` más enlace «Abrir el documento en una pestaña nueva», casilla «He leído el documento y estoy de acuerdo con su contenido», lienzo y botón «Firmar» (deshabilitado hasta tener firma y casilla). Estados: cargando, enlace no válido (410 → «Este enlace ya no es válido o ya se ha usado»), firmado («Gracias, el acta queda firmada. Recibirás una copia por correo»).

- [ ] **Step 1: Tests:** enlace válido muestra los datos y el `iframe` con `src="/api/sign/TOKEN/document"`; «Firmar» sigue deshabilitado hasta casilla y firma; al enviar hace `POST` con `{signature_png, consent: true}` y muestra el agradecimiento; 410 muestra el mensaje de enlace no válido; funciona sin sesión (no llama a `/auth/me`).
- [ ] **Step 2: Verifica que fallan.**
- [ ] **Step 3: Implementa** con los tokens de diseño existentes (claro y oscuro).
- [ ] **Step 4: Verifica** `npx vitest run`, `npx tsc --noEmit` y `npm run build`.
- [ ] **Step 5: Commit** `Firma: página pública de firma`.

### Task 9: Verificación real, documentación y entrega

**Files:**
- Modify: `README.md` o `docs/` donde se documentan las actas (sección «Firma de actas»: flujo, caducidad, qué prueba guarda, que es firma electrónica simple)

- [ ] **Step 1: Prueba visual de punta a punta** con Chromium/Playwright (disponible): arranca el servidor con una BD de prueba, crea un acta, pide la firma, abre el enlace con tamaño móvil, firma, y rasteriza el PDF final con `pdftoppm` para revisar que ambas firmas y la constancia están en su recuadro. Guarda las capturas fuera del repositorio y mira cada una.
- [ ] **Step 2: Suite completa:** `go vet ./...`, `go test ./...` con PostgreSQL, `npx vitest run`, `npx tsc --noEmit`, `npm run build`.
- [ ] **Step 3: Autorrevisión** del diff completo frente al diseño (cada requisito con su test).
- [ ] **Step 4: Parche:** `git format-patch origin/main --stdout > /mnt/user-data/outputs/firma-actas.patch`, comprobar que `git am` aplica limpio sobre `origin/main` en un clon, y enviarlo con `SendUserFile`.
