# Rediseño visual de la consola (web/)

Fecha: 2026-11-30. Estado: aprobado por Adri (2026-11-30), con tema claro y oscuro.

## Intención

La consola funciona pero parece una plantilla estándar. Se quiere que quien la abra por primera vez perciba algo nuevo, con personalidad propia y una composición agradable, adecuada al entorno de informática y administración de sistemas. El cambio es solo visual: no se toca lógica, API, rutas ni textos funcionales.

## Objetivos

- Identidad "centro de operaciones": tema oscuro protagonista y tema claro con la misma identidad (mismo acento menta/magenta, superficies claras con tinta verde petróleo), tipografía monoespaciada en datos (nombres de equipo, series, contadores, fechas), acentos de color en estados.
- Paleta elegida: **C** (menta `#2de2c8` + magenta `#ff5ca8` sobre verde petróleo oscuro). Tokens de la maqueta publicada.
- Primera impresión rehecha a fondo: menú lateral, Login y Resumen.
- El resto de páginas (~50) heredan el nuevo sistema por las clases existentes, y se retocan las que queden peor.
- Mantener accesibilidad actual: estados siempre con texto, foco visible, contraste suficiente, respeto de `prefers-reduced-motion`.

## No objetivos

- Rediseñar cada página con una composición propia.
- Cambiar flujos, textos de negocio, permisos o estructura de rutas.
- Añadir librerías de componentes o de iconos.

## Antiobjetivos (sería un fracaso aunque funcione)

- Que quede como la versión actual con otros colores.
- Que rompa las pruebas de `web/` o la accesibilidad.
- Que la consola dependa de internet al cargar (se despliega autoalojada, posiblemente sin salida a internet).
- Que sea recargada: decoración que estorbe a la lectura de tablas densas (Inventario).

## Restricciones

- React 18 + Vite; todo el estilo en `web/src/styles.css` con variables. Se compila e incrusta en el binario de Go (`web/embed.go`).
- Las pruebas usan Testing Library y buscan por rol y texto: se conservan roles, etiquetas y textos accesibles. Si un cambio de marcado (iconos, agrupación del menú) rompe una prueba, se ajusta la prueba solo si el comportamiento sigue igual.
- Sin recursos externos en ejecución: fuentes e iconos van dentro del paquete.

## Enfoques considerados

1. **Nueva piel y nuevo armazón (elegido).** Sistema visual nuevo en `styles.css` más rehacer `Layout`, `Login` y `Resumen`. Rápido, de bajo riesgo, deja el resto heredando.
2. Rediseño página a página: más coherente pero mucho más largo y arriesgado (Inventario ocupa 23 KB).
3. Solo piel: demasiado parecido a lo actual, contradice el objetivo.

## Diseño

**Sistema (`styles.css`).** Sustituir los tokens actuales por los de la paleta C, definidos para claro (base) y oscuro (`prefers-color-scheme: dark`), como ya hace la consola, sin selector manual: fondo, panel, panel elevado, línea, tinta, tinta apagada, acento, acento secundario, ok/aviso/error. Escala tipográfica con tres familias: display para títulos y cifras grandes, cuerpo para texto, mono para datos. Fondo con rejilla de puntos tenue y un resplandor suave del acento. Tarjetas con degradado sutil y borde fino; píldoras de estado con punto de color y texto; tablas con cabecera en mono mayúsculas. Se mantienen los nombres de clase que usan las páginas (`.content`, `.page-head`, `.btn`, `.badge`, tablas, formularios) para que hereden sin cambios de marcado.

**Menú lateral (`Layout.tsx`).** Los 21 enlaces se agrupan en Vigilancia, Parque, Control y Administración, cada uno con icono SVG propio (componente pequeño `Icon` con los trazos de la maqueta). Marca con logotipo, contador rojo en Alertas, bloque de usuario abajo. Los permisos mínimos por enlace no cambian. Barra superior con buscador visual y estado del servidor (solo presentación si no hay API de búsqueda; ver "Queda al constructor").

**Login (`Login.tsx`).** Composición en dos mitades: izquierda con red de nodos en canvas (estática con `prefers-reduced-motion`), titular y un pequeño bloque tipo terminal con el estado; derecha con el formulario. Se conservan los tres pasos (credenciales, código, alta de TOTP con QR), sus textos y su lógica.

**Resumen (`Summary.tsx`).** Medidor central de cumplimiento, tendencia de 90 días con área y punto final, fichas de cifras con barra, alertas con franja de gravedad, despliegues en curso y tabla de equipos que necesitan atención. Se usan los datos que el Resumen ya recibe; no se inventan fuentes nuevas. Los widgets del resumen personalizable siguen funcionando.

**Fuentes.** Chakra Petch (títulos), IBM Plex Sans (texto) y JetBrains Mono (datos), incluidas en el paquete mediante `@fontsource`, solo los subconjuntos latinos y los pesos usados. Pila de reserva con fuentes del sistema.

## Decisiones tomadas

- Elegidas por Adri: dirección "centro de operaciones", enfoque 1, paleta C.
- Mis llamadas, para revisar: tema claro y oscuro automáticos según el sistema (Adri lo pidió; sin selector manual por ahora); en claro el acento menta se oscurece para mantener contraste; fuentes autoalojadas con `@fontsource`; iconos SVG propios sin librería; texto del titular del Login "Todo tu parque, bajo control" (reemplazable).

## Queda al constructor

- Cómo mapear cada widget del Resumen actual al nuevo reparto de tarjetas.
- El buscador de la barra superior: si no existe búsqueda global, queda como acceso al Inventario filtrado, sin inventar API.
- Retoques por página tras ver la herencia (Inventario, Políticas, Alertas son los candidatos).
- Ajuste de pruebas afectadas por cambios de marcado.
- Verificación: `npm run build`, `npx vitest run` y revisión visual con capturas del Login, Resumen, Inventario y una página de formulario, en pantalla ancha y estrecha.
