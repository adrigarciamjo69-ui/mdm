# Soporte de Synology DSM Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (inline) to implement this plan task-by-task.

**Goal:** Que el agente inventaríe correctamente un NAS Synology con DSM 7 y que el instalador funcione con `/tmp` en `noexec`.

**Architecture:** Un fichero `dsm.go` con la detección y los lectores de DSM; `linux.go` los usa en `Identify`, `system`, `hardware`, `disks` y `software` cuando detecta DSM. El instalador `scripts/install.sh` elige una carpeta temporal desde la que se pueda ejecutar.

**Tech Stack:** Go 1.23, `testing`, `sh` POSIX.

**Spec:** `docs/superpowers/specs/2026-11-30-soporte-synology-dsm-design.md`

## Global Constraints

- Solo cambia el comportamiento cuando existe `/etc.defaults/VERSION` con `productversion`; Ubuntu, Debian y RHEL no cambian (las pruebas actuales siguen en verde sin tocarlas).
- Nombre del sistema exacto: `Synology DSM`. Fabricante exacto: `Synology`. Versión: `<productversion>-<buildnumber>` más ` Update <smallfixnumber>` solo si es distinto de vacío y de `0`.
- Los datos de prueba se guardan en `internal/agent/inventory/testdata/linux/synology/` con el serie enmascarado (`1630M2N000000`).
- Textos en español, como el resto del proyecto.
- Cada tarea termina con `go test ./...` en verde.

## Review Focus

- `/etc.defaults/VERSION` presente pero sin `buildnumber`: la versión no debe llevar un guion colgando.
- Un `INFO` sin `displayname` (solo `package`) o con líneas vacías y comillas: el paquete aparece con un nombre razonable y no rompe la lista.
- Volúmenes `/volumeUSB1` o `/volume1/@docker`: no se cuentan como volúmenes de datos.
- NAS sin `syno_serial`: el serie cae al DMI y no queda mezclado con el de otro equipo.
- `/var/packages` vacío o inexistente: la sección de software queda vacía, no como error.

---

### Task 1: Detección de DSM, sistema, modelo y serie

**Files:**
- Create: `internal/agent/inventory/dsm.go`, `internal/agent/inventory/dsm_test.go`
- Create: `internal/agent/inventory/testdata/linux/synology/` (`etc.defaults/VERSION`, `etc.defaults/synoinfo.conf`, `proc/sys/kernel/syno_serial`, `proc/sys/kernel/syno_hw_version`, `proc/sys/kernel/hostname`, `proc/sys/kernel/osrelease`, `proc/uptime`, `proc/cpuinfo`, `proc/meminfo`, `proc/mounts`, `etc/machine-id`; cpuinfo, meminfo y uptime copiados del fixture de Ubuntu)
- Modify: `internal/agent/inventory/linux.go` (`Identify`, `system`, `hardware`)

**Interfaces:**
- Produces: `parseKeyValues(b []byte) map[string]string` (líneas `clave="valor"`, ignora vacías y sin `=`); `dsmVersion(kv map[string]string) string`; `type dsmInfo struct{ Version, Model, Serial string }`; `func (c *linuxCollector) dsm() (dsmInfo, bool)`.

- [ ] **Step 1: Write the failing tests** en `dsm_test.go`: `TestDsmVersion` (tabla: `7.1.1`/`42962`/`10` → `7.1.1-42962 Update 10`; smallfix `0` o vacío → `7.1.1-42962`; sin buildnumber → `7.1.1`); `TestParseKeyValues` (comillas, líneas vacías, valor con `=`); `TestDSM_Identify` con el fixture: `OSName == "Synology DSM"`, `OSVersion == "7.1.1-42962 Update 10"`, `Manufacturer == "Synology"`, `Model == "RS3614RPxs"`, `Serial == "1630M2N000000"`; `TestDSM_SystemNoFallaSinOsRelease` (`Collect` no marca `system` como no disponible y `Hardware.Model`/`Serial` coinciden); `TestUbuntuSigueIgual` (el fixture de Ubuntu no es DSM: `dsm()` devuelve `false`).
- [ ] **Step 2: Run** `go test ./internal/agent/inventory/ -run 'DSM|Dsm|KeyValues|UbuntuSigue'`; Expected: FAIL (funciones no definidas / compilación) o fallo de aserciones.
- [ ] **Step 3: Implement** `dsm.go` con las firmas del bloque Interfaces y engancharlo en `Identify`, `system` (sin leer `os-release` si es DSM) y `hardware`.
- [ ] **Step 4: Run** `go test ./...`; Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Agente: reconoce Synology DSM (sistema, modelo y serie)"`.

### Task 2: Volúmenes de datos y paquetes de Synology

**Files:**
- Modify: `internal/agent/inventory/dsm.go`, `internal/agent/inventory/dsm_test.go`, `internal/agent/inventory/linux.go` (`disks`, `software`)
- Create: `internal/agent/inventory/testdata/linux/synology/var/packages/{ActiveBackup-Office365,SinNombre}/INFO`

**Interfaces:**
- Consumes: `dsm()` de la Tarea 1.
- Produces: `isDSMDataVolume(mount string) bool` (solo `/volume` seguido de dígitos); `parseSynoPackage(b []byte) (protocol.Software, bool)` (nombre: `displayname`, o `displayname_enu`, o `package`; versión: `version`; editor: `maintainer`; falso si no hay `package` ni nombre); `func (c *linuxCollector) dsmPackages() []protocol.Software`.

- [ ] **Step 1: Write the failing tests**: `TestIsDSMDataVolume` (`/volume1` y `/volume12` sí; `/`, `/volumeUSB1`, `/volume1/@accountdb/@accountcache`, `/volume` no); `TestParseSynoPackage` (INFO real de ActiveBackup-Office365: `Name == "Active Backup for Microsoft 365"`, `Version == "2.6.0-12871"`, `Publisher == "Synology Inc."`; INFO solo con `package` → nombre = `package`; INFO vacío → `false`); `TestDSM_DisksSoloVolumenes` (el fixture da `/volume1` y `/volume3`, ambos btrfs, y no `/`); `TestDSM_SoftwareDePaquetes` (2 paquetes en orden alfabético, sin error en `Collect` y sin `software` en `Unavailable`); `TestDSM_SinPaquetes` (sin `var/packages`: lista vacía y sin error).
- [ ] **Step 2: Run** `go test ./internal/agent/inventory/ -run 'DSM|Syno'`; Expected: FAIL.
- [ ] **Step 3: Implement** las funciones del bloque Interfaces y usarlas: en `disks`, filtrar con `isDSMDataVolume` solo si es DSM; en `software`, si es DSM devolver `dsmPackages()` sin intentar `dpkg` ni `rpm`.
- [ ] **Step 4: Run** `go test ./...`; Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Agente: volúmenes y paquetes de Synology DSM"`.

### Task 3: Instalador con `/tmp` en noexec y documentación

**Files:**
- Modify: `scripts/install.sh`, `docs/agente.md`
- Test: `scripts/install_noexec_test.sh`

**Interfaces:**
- Produces: en `install.sh`, `pick_tmp()` que crea el directorio temporal con `mktemp -d`, comprueba que se puede ejecutar un script de prueba dentro y, si no, prueba `/var/tmp`, `/root` y `/usr/local/tmp` y falla con un mensaje claro si ninguno sirve.

- [ ] **Step 1: Write the failing test** `install_noexec_test.sh`: monta un `tmpfs` con `noexec` y lo usa como `TMPDIR`; extrae `pick_tmp` de `install.sh` (con `sed -n '/^pick_tmp()/,/^}/p'`) y comprueba que el directorio devuelto permite ejecutar; segundo caso con un `TMPDIR` normal devuelve un directorio bajo `TMPDIR`. Si no se puede montar (sin root), el test se omite con mensaje.
- [ ] **Step 2: Run** `sh scripts/install_noexec_test.sh`; Expected: FAIL (`pick_tmp` no existe) o SKIP si no hay permisos.
- [ ] **Step 3: Implement** `pick_tmp` y sustituir el `mktemp -d` actual; actualizar `docs/agente.md`: DSM 7 soportado con limitaciones (sin parches, cifrado y cortafuegos desconocidos, se necesita SSH como root) y la nota del `noexec`.
- [ ] **Step 4: Run** `sh scripts/install_noexec_test.sh && sh -n scripts/install.sh && go test ./...`; Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Instalador: carpeta temporal ejecutable; documentación de Synology DSM"`.
