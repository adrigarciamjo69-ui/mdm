package inventory

import (
	"os"
	"path/filepath"
	"testing"
)

const synologyRoot = "testdata/linux/synology"

func dsmCollector() *linuxCollector {
	c := newLinux(synologyRoot, fakeRun(synologyRoot))
	c.statfs = func(string) (uint64, uint64, error) { return 100 << 30, 40 << 30, nil }
	return c
}

func TestDsmVersion(t *testing.T) {
	cases := []struct {
		name string
		kv   map[string]string
		want string
	}{
		{"completa", map[string]string{"productversion": "7.1.1", "buildnumber": "42962", "smallfixnumber": "10"}, "7.1.1-42962 Update 10"},
		{"sin actualización", map[string]string{"productversion": "7.2", "buildnumber": "64570", "smallfixnumber": "0"}, "7.2-64570"},
		{"smallfix vacío", map[string]string{"productversion": "7.2", "buildnumber": "64570", "smallfixnumber": ""}, "7.2-64570"},
		{"sin build", map[string]string{"productversion": "7.1.1"}, "7.1.1"},
	}
	for _, c := range cases {
		if got := dsmVersion(c.kv); got != c.want {
			t.Errorf("%s: %q, se esperaba %q", c.name, got, c.want)
		}
	}
}

func TestParseKeyValues(t *testing.T) {
	kv := parseKeyValues([]byte("package=\"A\"\n\nsin igual\nurl=\"http://x/?a=b\"\nvacio=\"\"\nsincomillas=7\n"))
	if kv["package"] != "A" || kv["url"] != "http://x/?a=b" || kv["vacio"] != "" || kv["sincomillas"] != "7" {
		t.Errorf("valores: %v", kv)
	}
	if _, ok := kv["sin igual"]; ok {
		t.Error("una línea sin «=» no debe crear clave")
	}
}

func TestDSM_Identify(t *testing.T) {
	id := dsmCollector().Identify(ctx)
	if id.OSName != "Synology DSM" || id.OSVersion != "7.1.1-42962 Update 10" || id.Manufacturer != "Synology" ||
		id.Model != "RS3614RPxs" || id.Serial != "1630M2N000000" || id.Hostname != "Servidor" {
		t.Errorf("identidad: %+v", id)
	}
	if id.HardwareID != "74d0a1b8f71845db8de5d34e42c75d03" {
		t.Errorf("el identificador de hardware debe seguir siendo el machine-id: %q", id.HardwareID)
	}
}

func TestDSM_SistemaYHardwareSinOsRelease(t *testing.T) {
	inv := dsmCollector().Collect(ctx)
	for _, s := range inv.Unavailable {
		if s == "system" || s == "hardware" {
			t.Errorf("la sección %s no debe faltar en DSM", s)
		}
	}
	if inv.System.OSName != "Synology DSM" || inv.System.OSVersion != "7.1.1-42962 Update 10" || inv.System.Kernel != "3.10.108" {
		t.Errorf("sistema: %+v", inv.System)
	}
	if h := inv.Hardware; h.Manufacturer != "Synology" || h.Model != "RS3614RPxs" || h.Serial != "1630M2N000000" || h.CPUModel == "" {
		t.Errorf("hardware: %+v", h)
	}
}

func TestDSM_ModeloYSerieAlternativos(t *testing.T) {
	c := dsmCollector()
	c.root = t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := c.root + "/" + rel
		if err := mkdirAndWrite(p, content); err != nil {
			t.Fatal(err)
		}
	}
	write("etc.defaults/VERSION", "productversion=\"7.2\"\nbuildnumber=\"64570\"\n")
	write("etc.defaults/synoinfo.conf", "unique=\"synology_geminilake_ds920+\"\n")
	if info, ok := c.dsm(); !ok || info.Model != "synology_geminilake_ds920+" || info.Serial != "" {
		t.Errorf("sin upnpmodelname ni syno_hw_version se usa «unique»: %+v ok=%v", info, ok)
	}
	write("proc/sys/kernel/syno_hw_version", "DS920+\n")
	if info, _ := c.dsm(); info.Model != "DS920+" {
		t.Errorf("se esperaba syno_hw_version: %+v", info)
	}
}

func TestUbuntuNoEsDSM(t *testing.T) {
	if _, ok := testCollector().dsm(); ok {
		t.Error("Ubuntu no debe detectarse como DSM")
	}
}

func mkdirAndWrite(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func TestIsDSMDataVolume(t *testing.T) {
	for mount, want := range map[string]bool{
		"/volume1": true, "/volume12": true, "/": false, "/volume": false, "/volumeUSB1": false,
		"/volume1/@accountdb/@accountcache": false, "/tmp": false, "/volume1/": false,
	} {
		if got := isDSMDataVolume(mount); got != want {
			t.Errorf("%q: %v, se esperaba %v", mount, got, want)
		}
	}
}

func TestParseSynoPackage(t *testing.T) {
	cases := []struct {
		name string
		info string
		want string // «nombre|versión|editor»; vacío si se descarta
	}{
		{"completo", "package=\"A\"\ndisplayname=\"Nombre A\"\ndisplayname_enu=\"Name A\"\nversion=\"2.6.0-12871\"\nmaintainer=\"Synology Inc.\"\n", "Nombre A|2.6.0-12871|Synology Inc."},
		{"solo displayname_enu", "package=\"B\"\ndisplayname_enu=\"Name B\"\nversion=\"1\"\n", "Name B|1|"},
		{"solo package", "package=\"C\"\nversion=\"1.0.0-0001\"\n", "C|1.0.0-0001|"},
		{"vacío", "", ""},
		{"solo ruido", "\n\nnada\n", ""},
	}
	for _, c := range cases {
		sw, ok := parseSynoPackage([]byte(c.info))
		got := ""
		if ok {
			got = sw.Name + "|" + sw.Version + "|" + sw.Publisher
		}
		if got != c.want {
			t.Errorf("%s: %q, se esperaba %q", c.name, got, c.want)
		}
	}
}

func TestDSM_DisksSoloVolumenesDeDatos(t *testing.T) {
	inv := dsmCollector().Collect(ctx)
	got := map[string]string{}
	for _, d := range inv.Disks {
		got[d.Mount] = d.Filesystem
	}
	if len(got) != 2 || got["/volume1"] != "btrfs" || got["/volume3"] != "btrfs" {
		t.Errorf("discos: %v", got)
	}
	for _, d := range inv.Disks {
		if d.Encrypted {
			t.Errorf("sin lsblk el cifrado no se puede afirmar: %+v", d)
		}
	}
	if inv.Security.DiskEncryption != "unknown" {
		t.Errorf("el cifrado debe ser desconocido, no %q", inv.Security.DiskEncryption)
	}
}

func TestDSM_SoftwareDePaquetes(t *testing.T) {
	inv := dsmCollector().Collect(ctx)
	for _, s := range inv.Unavailable {
		if s == "software" {
			t.Fatal("el software de DSM no debe quedar como no disponible")
		}
	}
	got := []string{}
	for _, s := range inv.Software {
		got = append(got, s.Name+"|"+s.Version+"|"+s.Publisher)
	}
	want := []string{"Active Backup for Microsoft 365|2.6.0-12871|Synology Inc.", "SinNombre|1.0.0-0001|", "Solo Ingles|3.2-9|Otro Editor"}
	if len(got) != len(want) {
		t.Fatalf("paquetes: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("paquete %d: %q, se esperaba %q", i, got[i], want[i])
		}
	}
}

func TestDSM_SinPaquetes(t *testing.T) {
	c := dsmCollector()
	c.root = t.TempDir()
	if err := mkdirAndWrite(c.root+"/etc.defaults/VERSION", "productversion=\"7.2\"\n"); err != nil {
		t.Fatal(err)
	}
	sw, err := c.software(ctx)
	if err != nil || len(sw) != 0 {
		t.Errorf("sin /var/packages: lista vacía y sin error, no %v / %v", sw, err)
	}
}

func TestDSM_SinSyno_SerialCaeAlDMI(t *testing.T) {
	c := dsmCollector()
	c.root = t.TempDir()
	for rel, content := range map[string]string{
		"etc.defaults/VERSION":            "productversion=\"7.2\"\nbuildnumber=\"64570\"\n",
		"sys/class/dmi/id/product_serial": "DMI-SERIE-1\n",
		"sys/class/dmi/id/sys_vendor":     "Fabricante DMI\n",
	} {
		if err := mkdirAndWrite(c.root+"/"+rel, content); err != nil {
			t.Fatal(err)
		}
	}
	m, _, serial := c.machine()
	if serial != "DMI-SERIE-1" || m != "Synology" {
		t.Errorf("sin syno_serial se usa el DMI y el fabricante sigue siendo Synology: %q %q", m, serial)
	}
}
