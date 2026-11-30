package inventory

import (
	"os"
	"path/filepath"
	"strings"

	"mdm/internal/protocol"
)

// Synology DSM no tiene /etc/os-release, dpkg ni rpm, y su DMI no identifica
// el NAS. Se reconoce por /etc.defaults/VERSION y se leen sus propios ficheros.

const (
	dsmOSName       = "Synology DSM"
	dsmManufacturer = "Synology"
)

// dsmInfo son los datos del NAS que DSM guarda en sus ficheros.
type dsmInfo struct {
	Version string // 7.1.1-42962 Update 10
	Model   string
	Serial  string
}

// parseKeyValues lee líneas «clave="valor"», como las de VERSION, synoinfo.conf
// y los INFO de los paquetes. Ignora las líneas vacías y las que no tienen «=».
func parseKeyValues(b []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(val), `"`)
	}
	return out
}

// dsmVersion compone «7.1.1-42962 Update 10»; sin actualización menor (vacía
// o 0) queda «7.1.1-42962», y sin número de compilación, solo «7.1.1».
func dsmVersion(kv map[string]string) string {
	v := kv["productversion"]
	if v == "" {
		return ""
	}
	if build := kv["buildnumber"]; build != "" {
		v += "-" + build
	}
	if fix := kv["smallfixnumber"]; fix != "" && fix != "0" {
		v += " Update " + fix
	}
	return v
}

// dsm devuelve los datos del NAS y verdadero si el sistema es un Synology DSM.
func (c *linuxCollector) dsm() (dsmInfo, bool) {
	b, err := c.read("etc.defaults/VERSION")
	if err != nil {
		return dsmInfo{}, false
	}
	kv := parseKeyValues(b)
	if kv["productversion"] == "" {
		return dsmInfo{}, false
	}
	syno, _ := c.read("etc.defaults/synoinfo.conf")
	conf := parseKeyValues(syno)
	model := conf["upnpmodelname"]
	if model == "" {
		model = c.readString("proc/sys/kernel/syno_hw_version")
	}
	if model == "" {
		model = conf["unique"]
	}
	return dsmInfo{Version: dsmVersion(kv), Model: model, Serial: c.readString("proc/sys/kernel/syno_serial")}, true
}

// machine devuelve fabricante, modelo y número de serie del equipo: los de
// Synology en un NAS (con los datos DMI como último recurso) y los DMI en el
// resto de sistemas.
func (c *linuxCollector) machine() (manufacturer, model, serial string) {
	manufacturer, model, serial = c.dmi("sys_vendor"), c.dmi("product_name"), c.dmi("product_serial")
	if d, ok := c.dsm(); ok {
		manufacturer = dsmManufacturer
		if d.Model != "" {
			model = d.Model
		}
		if d.Serial != "" {
			serial = d.Serial
		}
	}
	return manufacturer, model, serial
}

// isDSMDataVolume es verdadero para los volúmenes de datos de DSM (/volume1,
// /volume2…). Se excluyen la partición del sistema, los volúmenes externos
// (/volumeUSB1) y los montajes internos dentro de un volumen.
func isDSMDataVolume(mount string) bool {
	rest, ok := strings.CutPrefix(mount, "/volume")
	if !ok || rest == "" {
		return false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// parseSynoPackage convierte el INFO de un paquete de DSM en un programa
// instalado. El nombre es displayname, o displayname_enu, o el identificador
// del paquete; es falso si no hay ninguno.
func parseSynoPackage(b []byte) (protocol.Software, bool) {
	kv := parseKeyValues(b)
	name := ""
	for _, k := range []string{"displayname", "displayname_enu", "package"} {
		if kv[k] != "" {
			name = kv[k]
			break
		}
	}
	if name == "" {
		return protocol.Software{}, false
	}
	return protocol.Software{Name: name, Version: kv["version"], Publisher: kv["maintainer"]}, true
}

// dsmPackages lista los paquetes instalados leyendo /var/packages/*/INFO, en
// orden alfabético de carpeta. Un INFO ilegible o vacío se omite.
func (c *linuxCollector) dsmPackages() []protocol.Software {
	matches, _ := filepath.Glob(filepath.Join(c.root, "var/packages/*/INFO"))
	sw := []protocol.Software{}
	for _, m := range matches {
		b, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		if s, ok := parseSynoPackage(b); ok {
			sw = append(sw, s)
		}
	}
	return sw
}
