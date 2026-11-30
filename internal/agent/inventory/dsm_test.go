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
