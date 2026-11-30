# Firma electrónica de actas de entrega

## Intención y por qué
Las actas de entrega/devolución se generan fácilmente en la consola (PDF en el navegador), pero sin la firma de las dos partes no sirven. Hoy hay que imprimir, firmar y escanear. Se quiere pedir la firma al receptor desde el acta, que firme en su móvil u ordenador desde un enlace por correo, y que el PDF firmado por ambas partes quede adjunto al acta y a los activos.

## Objetivos
- Desde un acta confirmada, el técnico pulsa «Pedir firma», firma en pantalla y el receptor recibe un correo con un enlace.
- El receptor ve exactamente el PDF que firma, marca conformidad y firma con el dedo o el ratón. No necesita cuenta.
- El PDF final lleva las dos firmas y se adjunta al acta y a cada activo de sus líneas; ambas partes reciben copia por correo.
- Quedan pruebas: fecha y hora, IP, navegador, correo de destino y huella SHA-256 del documento original.
- Estados visibles: pendiente, firmada, caducada, anulada.

## No objetivos
- Firma cualificada o con certificado (PAdES). Es firma electrónica **simple**; si algún caso exige más, habría que integrar un proveedor externo.
- Varios firmantes, códigos por SMS/OTP, firmar PDF arbitrarios o borradores.
- Modificar un acta ya firmada (para corregir se anula y se crea otra).

## Anti-objetivos (fallaría aunque «funcione»)
- Que el documento final pase por manos del receptor o se pueda alterar antes de guardarse.
- Que el enlace sirva más de una vez, o después de caducar/anular.
- Que el enlace dé acceso a nada más que a ese documento.

## Restricciones
- El PDF del acta se genera en el navegador (`web/src/lib/deliveryPdf.ts`, jsPDF) y hoy no se guarda en el servidor. La posición del recuadro de firma varía con la longitud del acta (puede ir en la página 2+).
- El servidor no tiene librería PDF; hay que añadir una (pure Go).
- El servidor ya tiene SMTP con adjuntos (`notify.Message.Attachment`), almacén de ficheros por huella (`Files.Put`), documentos de activo (`asset_documents`), auditoría, cola de tareas y limitador de ritmo.
- La página de firma debe ser pública (la dirección `MDM_PUBLIC_URL` es accesible desde fuera) y funcionar bien en móvil.
- Idioma de la interfaz: español.

## Enfoques considerados
- **A. El navegador del receptor construye el PDF final y lo sube.** Rápido, pero el receptor podría alterar el contenido; prueba débil. Descartado.
- **B. Se congela el PDF al pedir la firma y el servidor estampa la firma del receptor.** El PDF que ve el receptor es el que se guardó (con huella) y el final lo construye el servidor. Elegido por el usuario. Coste: una dependencia PDF en Go.
- **C. Rehacer todo el PDF en Go.** Igual de fiable que B pero duplica el diseño del acta en dos sitios. Descartado.

## Diseño (enfoque B)

### Flujo
1. En el detalle de un acta **confirmada** aparece el bloque **Firma** con «Pedir firma». Un diálogo pide el correo del receptor (por defecto el del usuario del directorio) y la firma del técnico en un lienzo.
2. El navegador genera el PDF con `buildDeliveryPdf`, con la firma del técnico dibujada en el recuadro de la empresa, y calcula dónde está el recuadro del trabajador (página, x, y, ancho y alto en mm). Envía a `POST /deliveries/{id}/signature-requests` el PDF, el correo y ese recuadro.
3. El servidor valida (acta confirmada, no hay otra petición pendiente, PDF válido y de tamaño razonable), guarda el PDF y su SHA-256, crea la petición con un token aleatorio de 32 bytes (solo se guarda su hash), y envía el correo con `https://<MDM_PUBLIC_URL>/firmar/<token>`. Si el correo no está configurado o falla, el enlace también se muestra en pantalla para copiarlo y mandarlo por otro medio.
4. El receptor abre el enlace: ve datos del acta, el PDF, la casilla de conformidad y el lienzo. Al enviar, el servidor, en una transacción con bloqueo de la fila, comprueba que sigue pendiente y no caducada, estampa la firma en el recuadro con la librería PDF, añade bajo la firma una línea de constancia (fecha y hora, IP y los primeros caracteres de la huella del original) y guarda el PDF final.
5. El PDF final se registra como documento del acta y de **cada activo** de sus líneas (`Acta-<número>-firmada.pdf`) y se envía copia al receptor y al técnico que la pidió (con la cola de tareas y reintentos).

### Datos (migración `0025_firmas.sql`)
Tabla `signature_requests`: `id`, `delivery_id` (FK), `token_hash` (único), `recipient_email`, `status` (`pendiente|firmada|caducada|anulada`), `original_sha256`, `signer_box` (jsonb), `created_by`, `created_at`, `expires_at`, `signed_at`, `signer_ip`, `signer_user_agent`, `signature_png` (bytea, ≤ 200 KB), `final_sha256`. Índice único parcial: una sola petición `pendiente` por acta.

### API
Administración (sesión de consola):
- `POST /deliveries/{id}/signature-requests` (operador): crea y envía. 201 con estado y enlace.
- `GET /deliveries/{id}/signature` (lectura): última petición y su estado.
- `POST /deliveries/{id}/signature-requests/{rid}/cancel` (operador): anula.
- `POST /deliveries/{id}/signature-requests/{rid}/resend` (operador): anula la anterior y crea una nueva con enlace nuevo.

Pública (sin sesión, con limitador por IP, `Cache-Control: no-store`, `Referrer-Policy: no-referrer`):
- `GET /api/sign/{token}` → datos mínimos y estado.
- `GET /api/sign/{token}/document` → PDF original, solo mientras esté pendiente.
- `POST /api/sign/{token}` `{signature_png, consent: true}` → estampa y cierra. Un token inexistente, caducado, usado o anulado responde igual de genérico (404/410) para no filtrar información.

### Consola
- Detalle del acta: bloque **Firma** con chip de estado y acciones (Pedir firma, Reenviar, Anular, Descargar firmado).
- Lienzo de firma reutilizable (con «Borrar» y firma vacía no permitida).
- Página pública `/firmar/:token` fuera del layout autenticado, mínima, pensada para móvil.

### Caducidad
7 días. Se comprueba al acceder y un trabajo periódico marca las caducadas.

### Auditoría
`signature.requested`, `signature.signed` (con IP y huellas), `signature.cancelled`, `signature.expired`; una entrada por evento.

### Seguridad
Token de un solo uso con hash en BD; validación de la firma (PNG real, tamaño máximo, no en blanco); el PDF recibido del técnico se valida (`%PDF-`, tamaño) y el del receptor nunca se acepta del navegador; el servidor sirve el PDF original desde su almacén.

## Decisiones tomadas por el constructor (a revisar)
- Constancia como línea de texto bajo la firma, no como página extra; la prueba completa queda en BD y en la auditoría.
- Enlace visible para copiar como alternativa al correo.
- Copia final también al técnico que pidió la firma.
- Los activos sin línea vinculada no reciben documento (solo el acta).
- Límites: PDF ≤ 5 MB, firma ≤ 200 KB.

## Pendiente para el plan
- Elegir y verificar la librería PDF (candidata: `pdfcpu`, Apache-2.0, pure Go) y comprobar que se puede descargar en este entorno.
- Cómo guardar el PDF final también en el acta (nueva columna o relación).
- Comprobar que el recuadro en mm calculado en el navegador coincide con el estampado (prueba visual con capturas).
- Texto legal exacto de la casilla de conformidad.
