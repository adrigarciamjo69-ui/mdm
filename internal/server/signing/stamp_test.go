package signing

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "acta.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// redPNG devuelve un PNG de w×h píxeles de rojo opaco.
func redPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// render rasteriza una página a 100 ppp.
func render(t *testing.T, pdf []byte, page string) image.Image {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "p")
	if b, err := exec.Command("pdftoppm", "-r", "100", "-f", page, "-l", page, "-png", in, out).CombinedOutput(); err != nil {
		t.Fatalf("pdftoppm: %v %s", err, b)
	}
	files, _ := filepath.Glob(out + "*.png")
	if len(files) != 1 {
		t.Fatalf("esperaba 1 imagen, hay %v", files)
	}
	f, _ := os.Open(files[0])
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// countRed cuenta píxeles rojos dentro del rectángulo en mm (origen arriba a la izquierda).
func countRed(img image.Image, x, y, w, h float64) int {
	const ppm = 100 / 25.4
	n := 0
	for py := int(y * ppm); py < int((y+h)*ppm); py++ {
		for px := int(x * ppm); px < int((x+w)*ppm); px++ {
			r, g, b, _ := img.At(px, py).RGBA()
			if r>>8 > 200 && g>>8 < 80 && b>>8 < 80 {
				n++
			}
		}
	}
	return n
}

func TestStamp_PlacesImageOnRequestedPage(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("falta pdftoppm")
	}
	box := Box{Page: 2, X: 20, Y: 100, W: 80, H: 30, CaptionY: 134}
	out, err := Stamp(fixture(t), redPNG(t, 200, 80), box, "Firmado electrónicamente")
	if err != nil {
		t.Fatal(err)
	}
	if err := api.Validate(bytes.NewReader(out), nil); err != nil {
		t.Fatalf("el PDF resultante no valida: %v", err)
	}
	if n, err := api.PageCount(bytes.NewReader(out), nil); err != nil || n != 2 {
		t.Fatalf("páginas: %d %v", n, err)
	}
	p2 := render(t, out, "2")
	inside := countRed(p2, box.X-1, box.Y-1, box.W+2, box.H+2) // 1 mm de margen por el redondeo del rasterizado
	outside := countRed(p2, 0, 0, 210, 297) - inside
	if inside < 1000 {
		t.Fatalf("pocos píxeles rojos dentro del recuadro: %d", inside)
	}
	if outside > 20 {
		t.Fatalf("hay %d píxeles rojos fuera del recuadro", outside)
	}
	if n := countRed(render(t, out, "1"), 0, 0, 210, 297); n != 0 {
		t.Fatalf("la página 1 no debe cambiar: %d píxeles rojos", n)
	}
}

func TestStamp_Rejects(t *testing.T) {
	good := redPNG(t, 20, 10)
	if _, err := Stamp(fixture(t), good, Box{Page: 3, X: 10, Y: 10, W: 50, H: 20, CaptionY: 40}, "x"); err == nil {
		t.Error("página inexistente debe fallar")
	}
	if _, err := Stamp(fixture(t), []byte("no es un png"), Box{Page: 1, X: 10, Y: 10, W: 50, H: 20, CaptionY: 40}, "x"); err == nil {
		t.Error("PNG inválido debe fallar")
	}
	if _, err := Stamp([]byte("no es un pdf"), good, Box{Page: 1, X: 10, Y: 10, W: 50, H: 20, CaptionY: 40}, "x"); err == nil {
		t.Error("PDF inválido debe fallar")
	}
	if (Box{}).Valid() {
		t.Error("Box vacío no es válido")
	}
	if !(Box{Page: 1, X: 10, Y: 10, W: 50, H: 20, CaptionY: 40}).Valid() {
		t.Error("Box correcto debe ser válido")
	}
	if (Box{Page: 1, X: 200, Y: 10, W: 50, H: 20, CaptionY: 40}).Valid() {
		t.Error("Box fuera de A4 no es válido")
	}
}

// countDark cuenta píxeles oscuros (texto gris/negro) dentro del rectángulo en mm.
func countDark(img image.Image, x, y, w, h float64) int {
	const ppm = 100 / 25.4
	n := 0
	for py := int(y * ppm); py < int((y+h)*ppm); py++ {
		for px := int(x * ppm); px < int((x+w)*ppm); px++ {
			r, g, b, _ := img.At(px, py).RGBA()
			if r>>8 < 150 && g>>8 < 150 && b>>8 < 150 {
				n++
			}
		}
	}
	return n
}

func TestStamp_LongCaptionWrapsInsideBox(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("falta pdftoppm")
	}
	box := Box{Page: 2, X: 20, Y: 100, W: 60, H: 30, CaptionY: 134}
	caption := "Firmado electrónicamente el 01/12/2026 08:10 · IP 2001:db8:85a3:0000:0000:8a2e:0370:7334 · huella 3fa9c1d2e4b5a687"
	out, err := Stamp(fixture(t), redPNG(t, 200, 80), box, caption)
	if err != nil {
		t.Fatal(err)
	}
	p2 := render(t, out, "2")
	// Ni una gota de texto a la derecha del recuadro (el rojo de la firma no cuenta como oscuro).
	if n := countDark(p2, box.X+box.W+1, box.CaptionY-6, 40, 12); n != 0 {
		t.Fatalf("la constancia se sale del recuadro: %d píxeles", n)
	}
	// Y sí hay texto dentro, en más de una línea.
	if n := countDark(p2, box.X, box.CaptionY-6, box.W, 7); n < 30 {
		t.Fatalf("no se ve la constancia dentro del recuadro: %d", n)
	}
}
