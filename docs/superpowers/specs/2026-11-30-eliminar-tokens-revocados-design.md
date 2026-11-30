# Eliminar tokens de inscripción revocados

## Problema
Los tokens de inscripción (agentes y Android) solo se pueden revocar, así que la lista crece sin límite.

## Decisiones
- Solo se pueden eliminar tokens **revocados**; uno activo hay que revocarlo antes (409 si no).
- No se tocan los caducados ni los agotados (posible ampliación futura).
- Permiso: el mismo que revocar (operador o administrador).
- Cada token eliminado deja su propia entrada de auditoría (`token.deleted` / `android.token_deleted`) con su nombre y el autor.
- Los equipos ya inscritos no se ven afectados (no hay clave foránea hacia el token).

## API
- `DELETE /enrollment-tokens/{id}` → 204 · 404 si no existe · 409 si no está revocado.
- `POST /enrollment-tokens/purge-revoked` → 200 `{"deleted": n}`.
- Lo mismo bajo `/android/enrollment-tokens`. Un token de Android revocado ya no existe en Google, así que no se llama a Google.

## Consola
- Botón «Eliminar» en cada fila revocada, con confirmación.
- Botón «Eliminar todos los revocados (N)» con confirmación que muestra el número; oculto si N = 0.
