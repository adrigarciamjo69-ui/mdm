# Soporte de Synology DSM en el agente

Fecha: 2026-11-30. Estado: aprobado por Adri (propuesta del 2026-11-30 y datos reales de un RS3614RPxs con DSM 7.1.1).

## Intención

El agente Linux ya se instala en un Synology con DSM 7 (usa systemd), pero el inventario sale mal: DSM no tiene `/etc/os-release` (la sección de sistema falla entera), los datos DMI no identifican el NAS, no hay `dpkg` ni `rpm` y `lsblk` no existe. Se quiere que un NAS Synology aparezca en la consola con su sistema, modelo, serie, volúmenes y paquetes instalados.

## Objetivos

- Detectar DSM por `/etc.defaults/VERSION` (claves `productversion`, `buildnumber`, `smallfixnumber`).
- Sistema: nombre «Synology DSM», versión `7.1.1-42962 Update 10` (sin «Update» si `smallfixnumber` es vacío o 0).
- Hardware: fabricante «Synology»; modelo de `upnpmodelname` de `/etc.defaults/synoinfo.conf` (si falta, `/proc/sys/kernel/syno_hw_version`, y si no, `unique`); serie de `/proc/sys/kernel/syno_serial` (si falta, el DMI). CPU y memoria como en Linux.
- Discos: solo los volúmenes de datos (punto de montaje `/volumeN`).
- Software: un registro por paquete de `/var/packages/*/INFO` (claves `displayname`, o `displayname_enu`, o `package`; `version`; `maintainer`).
- Instalador: si el directorio temporal no permite ejecutar (`noexec`, caso de DSM), usar otra carpeta sin que el usuario tenga que hacer nada.
- Documentar DSM 7 como soportado con limitaciones en `docs/agente.md`.

## No objetivos

- Parches de DSM (se gestionan con el gestor de DSM; el agente seguirá avisando de que no usa apt ni dnf).
- DSM 6 y anteriores (sin systemd), modelos ARM de 32 bits.
- Detectar cifrado o cortafuegos de DSM: se quedan como «desconocido».
- Cambiar el identificador de hardware: se mantiene (SMBIOS válido o `machine-id`) para no duplicar equipos ya inscritos.

## Antiobjetivos

- Cambiar el comportamiento en Ubuntu, Debian o RHEL.
- Inventar estados que no se pueden comprobar.
- Mostrar la partición del sistema (`/`) como disco: es pequeña y daría falsas alertas de poco espacio.

## Enfoque

Un único colector Linux con ramas para DSM, en un fichero nuevo `internal/agent/inventory/dsm.go`, en lugar de un colector aparte: comparten `/proc`, red y la mayoría del inventario. Los datos de prueba son salidas reales de un DSM 7.1.1 (con el serie enmascarado).

## Queda al constructor

Nombres internos, y los casos límite de los ficheros `INFO` (sin `displayname`, comillas, líneas vacías).
