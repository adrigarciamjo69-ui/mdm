#!/bin/sh
# Comprueba que el instalador elige una carpeta temporal desde la que se puede
# ejecutar, también cuando TMPDIR apunta a una partición montada con noexec
# (como /tmp en Synology DSM). Necesita root para montar un tmpfs; sin permiso
# solo se ejecuta la primera comprobación.
set -u
HERE="$(cd "$(dirname "$0")" && pwd)"
FUNCS="$(mktemp)"
WORK="$(mktemp -d)"
NOEXEC="$WORK/noexec"
MOUNTED=0
cleanup() {
    [ "$MOUNTED" -eq 1 ] && umount "$NOEXEC" 2>/dev/null
    rm -rf "$WORK" "$FUNCS"
}
trap cleanup EXIT

# Solo las funciones del instalador, sin ejecutar el resto.
sed -n '/^can_exec()/,/^}/p; /^pick_tmp()/,/^}/p' "$HERE/install.sh" > "$FUNCS"
[ -s "$FUNCS" ] || { echo "FALLO: install.sh no define can_exec ni pick_tmp"; exit 1; }
. "$FUNCS"

fail=0
check() { # check <descripción> <resultado 0=ok>
    if [ "$2" -eq 0 ]; then echo "ok    $1"; else echo "FALLO $1"; fail=1; fi
}

# 1. Con un TMPDIR normal se usa ese directorio y se puede ejecutar en él.
mkdir -p "$WORK/normal"
d="$(TMPDIR="$WORK/normal" pick_tmp)"
case "$d" in "$WORK/normal"/*) check "TMPDIR normal: se usa" 0 ;; *) check "TMPDIR normal: se usa ($d)" 1 ;; esac
can_exec "$d"; check "TMPDIR normal: se puede ejecutar" $?
rm -rf "$d"

# 2. Con TMPDIR en noexec se elige otra carpeta en la que sí se puede ejecutar.
mkdir -p "$NOEXEC"
if mount -t tmpfs -o noexec tmpfs "$NOEXEC" 2>/dev/null; then
    MOUNTED=1
    d="$(TMPDIR="$NOEXEC" pick_tmp)"
    rc=$?
    check "noexec: encuentra una carpeta alternativa" $rc
    case "$d" in "$NOEXEC"/*) check "noexec: no usa la carpeta noexec ($d)" 1 ;; *) check "noexec: no usa la carpeta noexec" 0 ;; esac
    can_exec "$d"; check "noexec: la carpeta elegida permite ejecutar" $?
    rm -rf "$d"
else
    echo "OMITIDO la comprobación con noexec: hace falta root para montar un tmpfs"
fi

exit "$fail"
