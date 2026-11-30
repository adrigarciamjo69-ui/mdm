# Rediseño visual de la consola, plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Dar a la consola (`web/`) una identidad visual propia de centro de operaciones, con tema claro y oscuro y la paleta C, sin cambiar lógica ni textos funcionales.

**Architecture:** Se reescribe el sistema de variables de `styles.css` conservando los nombres de variable y de clase existentes como alias, de modo que las ~50 páginas lo heredan. Se rehacen a fondo `Layout` (menú agrupado con iconos), `Login` (dos mitades) y `Summary` (medidor, tendencias, fichas). Fuentes autoalojadas con `@fontsource`; iconos SVG propios.

**Tech Stack:** React 18, Vite 5, TypeScript, Vitest + Testing Library, CSS plano.

**Spec:** `docs/superpowers/specs/2026-11-30-consola-rediseno-design.md`

## Global Constraints

- Paleta C. Oscuro: fondo `#07141a`, panel `#0c1f27`, panel elevado `#112a35`, línea `#1d4150`, tinta `#e4f6f6`, apagada `#85aab3`, acento `#2de2c8`, secundario `#ff5ca8`, ok `#7be495`, aviso `#ffc15a`, error `#ff6a7d`. Claro: mismo acento oscurecido hasta cumplir contraste 4.5:1 sobre el fondo claro, superficies claras con tinta verde petróleo.
- Tema por `prefers-color-scheme`, sin selector manual. Solo `color-scheme` y variables; nada se estiliza dentro de los bloques de tema salvo variables.
- Se conservan los nombres de variable actuales (`--paper --surface --sunken --ink --steel --line --line-strong --accent --accent-ink --accent-soft --ok --ok-soft --warn --warn-soft --idle --idle-soft --bad --bad-soft --font --mono --radius --sidebar`) y se añaden `--accent-2`, `--glow`, `--display`.
- Fuentes: Chakra Petch (títulos y cifras grandes), IBM Plex Sans (texto), JetBrains Mono (datos), por `@fontsource`, solo subconjunto latino y pesos usados. Sin peticiones a internet en ejecución.
- Iconos SVG propios, sin librería. Los iconos llevan `aria-hidden="true"`.
- No cambian rutas, permisos (`min`), textos ni nombres accesibles existentes. Estados siempre con texto. Foco visible. `prefers-reduced-motion` desactiva animaciones.
- Cada tarea termina con `cd web && npm run build && npx vitest run` en verde.

## Review Focus

- Contraste en tema claro del acento, enlaces y píldoras de estado (el menta no sirve como texto sobre blanco).
- Hostnames, series y correos largos en tablas y menú: deben cortar o envolver sin desbordar la página.
- Estados vacíos y de carga (`NoEnrollments`, sin métricas, `Cargando…`): deben verse completos con el nuevo marco, sin tarjetas vacías.
- Pantallas estrechas (≤760 px): el menú sigue siendo utilizable y el Login pasa a una columna.
- Usuario con `prefers-reduced-motion`: el fondo del Login se pinta una vez, sin bucle.

---

### Task 1: Tokens, fuentes y base visual

**Files:**
- Modify: `web/package.json` (dependencias `@fontsource/chakra-petch`, `@fontsource/ibm-plex-sans`, `@fontsource/jetbrains-mono`)
- Modify: `web/src/main.tsx` (importar los pesos usados, subconjunto `latin` y `latin-ext`, antes de `./styles.css`)
- Modify: `web/src/styles.css` (bloque `:root`, claro, y su variante oscura; base, tipografía, tarjetas, botones, píldoras de estado, tablas, formularios, diálogos)
- Create: `web/src/test/theme.test.ts`

**Interfaces:**
- Produces: variables CSS de las Global Constraints; clases existentes restiladas sin cambiar nombres; utilidades nuevas `.glow-bg` (fondo con rejilla de puntos y resplandor, aplicado a `body`), `.card` (superficie con degradado y borde fino) y `.eyebrow` (mono mayúsculas) para las tareas 2 a 4.

- [ ] **Step 1: Write the failing test** `theme.test.ts`: lee `styles.css`, extrae las variables del bloque `:root` base y del bloque oscuro, y define `contrast(a, b): number` (WCAG). Aserciones: en ambos temas `ink/paper ≥ 7`, `steel/surface ≥ 4.5`, `accent/paper ≥ 4.5`, `accent-ink/accent ≥ 4.5`, y `ok`, `warn`, `bad` frente a su `*-soft` y a `surface` ≥ 4.5. Test extra: el CSS no contiene `url(http` ni `@import url(`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/test/theme.test.ts` y comprobar que falla (valores actuales no cumplen o las variables nuevas no existen).
- [ ] **Step 3: Instalar fuentes** (`npm i @fontsource/chakra-petch @fontsource/ibm-plex-sans @fontsource/jetbrains-mono`) y reescribir los tokens y estilos base. Claro: elegir un acento menta oscuro (verde petróleo) que pase el test; oscuro: valores de las Global Constraints.
- [ ] **Step 4: Run** el test del tema y `npx vitest run`. Esperado: PASS.
- [ ] **Step 5: Build y revisión rápida** con `npm run build`; comprobar que `dist/` no referencia hosts externos (`grep -r "fonts.googleapis" dist` sin resultados).
- [ ] **Step 6: Commit** `git commit -m "Consola: nuevo sistema visual (paleta C, claro y oscuro)"`.

### Task 2: Iconos y menú lateral agrupado

**Files:**
- Create: `web/src/components/Icon.tsx`
- Modify: `web/src/components/Layout.tsx`
- Modify: `web/src/styles.css` (sidebar, marca, grupos, estado activo, barra superior)
- Test: `web/src/components/Layout.test.tsx`

**Interfaces:**
- Produces: `export type IconName = "grid" | "bell" | "act" | "pc" | "users" | "key" | "file" | "layers" | "shield" | "box" | "send" | "wrench" | "term" | "zap" | "chart" | "qr" | "adm" | "clip" | "mega" | "and" | "set" | "search"`; `export default function Icon({ name, size = 17 }: { name: IconName; size?: number }): JSX.Element` (SVG 24×24, trazo `currentColor`, `aria-hidden="true"`). Los trazos salen de la maqueta publicada (`/home/claude/mockup/index.html`, objeto `icons`).
- Produces: en `Layout.tsx`, `links` pasa a `NAV_GROUPS: { title: string; items: { to: string; label: string; icon: IconName; min: Role; end?: boolean }[] }[]` con los grupos Vigilancia (Resumen, Alertas, Actividad), Parque (Inventario, Usuarios, Licencias, Doc. Entrega), Control (Grupos, Políticas, Software, Despliegues, Parches, Scripts, Automatizaciones, Informes) y Administración (Inscripción, Administradores, Auditoría, Avisos, Android, Ajustes), con las mismas rutas y `min` que hoy.

- [ ] **Step 1: Write the failing tests** en `Layout.test.tsx` (usar `src/test/render.tsx` y `mockApi`): con rol admin, `getByRole("navigation", { name: "Principal" })` contiene los 21 enlaces por nombre; hay 4 encabezados de grupo (`Vigilancia`, `Parque`, `Control`, `Administración`); con rol `readonly` no aparece ningún enlace de Administración ni el encabezado vacío `Administración`; con 7 alertas el enlace de Alertas sigue exponiendo "7 sin resolver"; los SVG del menú tienen `aria-hidden`.
- [ ] **Step 2: Run** `npx vitest run src/components/Layout.test.tsx`; esperado: FAIL (sin encabezados de grupo).
- [ ] **Step 3: Implement** `Icon.tsx` y reestructurar `Layout.tsx` con `NAV_GROUPS`, filtrando por `can(min)` y ocultando grupos sin elementos visibles. Añadir en la barra superior el bloque de estado del servidor solo como presentación (sin llamadas nuevas). El buscador queda como enlace a `/inventario` con el texto "Buscar equipo, persona o nº de serie" (sin API nueva).
- [ ] **Step 4: Run** `npx vitest run` completo; esperado: PASS, incluido `App.test.tsx` (nombres del menú intactos).
- [ ] **Step 5: Commit** `git commit -m "Consola: menú lateral agrupado con iconos"`.

### Task 3: Login en dos mitades

**Files:**
- Create: `web/src/components/NetBackdrop.tsx`
- Modify: `web/src/pages/Login.tsx` (solo marcado y clases; ni lógica ni textos)
- Modify: `web/src/styles.css` (`.login`, `.login-hero`, `.login-panel`, `.qr`, `.secret`, `.code-input`)
- Test: `web/src/pages/Login.test.tsx` (ampliar)

**Interfaces:**
- Produces: `export default function NetBackdrop(): JSX.Element`, un `<canvas aria-hidden="true">` que dibuja nodos y líneas con el color de `--accent`; si `matchMedia("(prefers-reduced-motion: reduce)").matches` pinta un solo fotograma sin `requestAnimationFrame`; cancela la animación al desmontarse.

- [ ] **Step 1: Write the failing tests** en `Login.test.tsx`: el canvas existe y tiene `aria-hidden="true"`; el titular "Todo tu parque, bajo control" se ve; con `matchMedia` simulado como reduced-motion, `requestAnimationFrame` no se llama (espía); las pruebas actuales de los tres pasos siguen pasando sin tocarlas. En jsdom hay que simular `HTMLCanvasElement.prototype.getContext` en `src/test/setup.ts`.
- [ ] **Step 2: Run** `npx vitest run src/pages/Login.test.tsx`; esperado: FAIL (no hay canvas ni titular).
- [ ] **Step 3: Implement** `NetBackdrop.tsx` y rehacer el marcado de `Login.tsx` en `.login` con `section.login-hero` (marca, titular, bloque tipo terminal decorativo `aria-hidden`) y `section.login-panel` con los formularios actuales sin cambios. En una columna bajo 900 px.
- [ ] **Step 4: Run** `npx vitest run`; esperado: PASS.
- [ ] **Step 5: Commit** `git commit -m "Consola: login en dos mitades"`.

### Task 4: Resumen con medidor, tendencias y fichas

**Files:**
- Create: `web/src/components/ComplianceRing.tsx`
- Modify: `web/src/components/TrendChart.tsx` (área con degradado, rejilla discontinua, punto final destacado; mismas props y mismo `aria-label`)
- Modify: `web/src/pages/Summary.tsx` (solo presentación de `status`, `alerts`, `review`, `trends`, `recent`; mismos datos, `SECTIONS`, `SectionKey` y personalización)
- Modify: `web/src/styles.css` (`.fleet-bar`, `.issues`, `.trend`, `.summary-block`, tablas del resumen)
- Test: `web/src/components/ComplianceRing.test.tsx`; ampliar `web/src/pages/Summary.test.tsx` si existe, o crear el caso en `App.test.tsx`

**Interfaces:**
- Produces: `export default function ComplianceRing({ total, compliant, noncompliant, unknown }: { total: number; compliant: number; noncompliant: number; unknown: number }): JSX.Element` con `role="img"` y `aria-label` "Cumplimiento: X % de Y equipos", centro con el porcentaje con una decimal en formato español (`93,9 %`); con `total = 0` muestra "Sin datos" y no divide.
- Consumes: `formatNumber` de `../lib/format`; datos de `SummaryData.compliance` (`compliant`, `noncompliant`, `unknown`).

- [ ] **Step 1: Write the failing tests**: `ComplianceRing` con 387/19/6 de 412 expone `aria-label` con "93,9" ; con `total=0` muestra "Sin datos" sin `NaN`. En el Resumen, con datos de `fixtures.ts`: sigue habiendo los enlaces a `/dispositivos?status=…` y a `/alertas?gravedad=…`, y el botón "Personalizar" abre el diálogo.
- [ ] **Step 2: Run** esos tests; esperado: FAIL (`ComplianceRing` no existe).
- [ ] **Step 3: Implement** `ComplianceRing` (círculos SVG con `stroke-dasharray`) y recolocar en `Summary.tsx` el bloque "Estado del parque" con el medidor junto a la leyenda existente, las fichas de cifras con barra y las alertas con franja de gravedad. Si `s.compliance` no existe, el medidor se omite y queda la barra de estado actual.
- [ ] **Step 4: Run** `npx vitest run`; esperado: PASS.
- [ ] **Step 5: Commit** `git commit -m "Consola: resumen con medidor y tendencias nuevas"`.

### Task 5: Barrido del resto de páginas y verificación visual

**Files:**
- Modify: `web/src/styles.css` y, solo si hace falta, el marcado de las páginas que queden mal (candidatas: `Inventario.tsx`, `Policies.tsx`, `Alerts.tsx`, `Users.tsx`, diálogos y `DataTable`)
- Create: `web/scripts/screens.mjs` (captura con Playwright de Login, Resumen, Inventario, Políticas y un formulario, en claro y oscuro, a 1360 y 390 px de ancho; intercepta `/api/*` con los datos de `src/test/fixtures.ts`)

**Interfaces:**
- Consumes: variables y utilidades de la Tarea 1, `Icon` de la Tarea 2.

- [ ] **Step 1: Buscar restos** con `grep -rn "#[0-9a-fA-F]\{3,6\}" web/src --include=*.tsx --include=*.css` fuera del bloque de tokens; sustituir cada color fijo por su variable.
- [ ] **Step 2: Ejecutar** `node web/scripts/screens.mjs` y revisar las capturas contra el Review Focus: hostnames largos, estados vacíos, 390 px, ambos temas.
- [ ] **Step 3: Corregir** lo que se vea roto o con poco contraste en las páginas candidatas; mantener roles y textos accesibles.
- [ ] **Step 4: Run** `npm run build && npx vitest run`; esperado: PASS, sin errores de TypeScript.
- [ ] **Step 5: Actualizar** la sección de consola en `README.md` con una línea sobre fuentes autoalojadas y temas, y hacer commit `git commit -m "Consola: barrido visual y capturas de verificación"`.
