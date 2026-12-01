// Package signing estampa firmas en PDF y atiende la firma pública de actas.
package signing

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"strconv"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const (
	pageWmm = 210.0
	pageHmm = 297.0
	ptPerMM = 72.0 / 25.4
)

// Box es el área de firma en el PDF: milímetros, origen arriba a la izquierda,
// Page empieza en 1. W×H es el área de la firma; CaptionY, la línea base del
// texto de constancia.
type Box struct {
	Page     int     `json:"page"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	CaptionY float64 `json:"caption_y"`
}

// Valid indica si el recuadro tiene sentido dentro de una página A4.
func (b Box) Valid() bool {
	return b.Page >= 1 && b.W > 0 && b.H > 0 && b.X >= 0 && b.Y >= 0 &&
		b.X+b.W <= pageWmm && b.Y+b.H <= pageHmm && b.CaptionY > 0 && b.CaptionY <= pageHmm
}

// Stamp estampa la firma (PNG) escalada para caber en el recuadro, centrada y
// con su proporción, y la línea de constancia en la página indicada.
func Stamp(pdf, sigPNG []byte, box Box, caption string) ([]byte, error) {
	if !box.Valid() {
		return nil, errors.New("recuadro de firma no válido")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(sigPNG))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return nil, fmt.Errorf("la firma no es un PNG válido: %w", err)
	}
	dims, err := api.PageDims(bytes.NewReader(pdf), nil)
	if err != nil {
		return nil, fmt.Errorf("PDF no válido: %w", err)
	}
	if box.Page > len(dims) {
		return nil, fmt.Errorf("el PDF no tiene la página %d", box.Page)
	}
	pageH := dims[box.Page-1].Height / ptPerMM // mm

	// Ajuste a W×H conservando la proporción.
	fw, fh := box.W, box.W*float64(cfg.Height)/float64(cfg.Width)
	if fh > box.H {
		fh, fw = box.H, box.H*float64(cfg.Width)/float64(cfg.Height)
	}
	x := box.X + (box.W-fw)/2
	yBottom := pageH - (box.Y + (box.H-fh)/2 + fh)
	scale := fw * ptPerMM / float64(cfg.Width) // 1 px = 1 pt en pdfcpu

	pages := []string{strconv.Itoa(box.Page)}
	imgDesc := fmt.Sprintf("pos:bl, off:%.3f %.3f, scale:%.5f abs, rot:0, op:1", x, yBottom, scale)
	wm, err := api.ImageWatermarkForReader(bytes.NewReader(sigPNG), imgDesc, true, false, types.MILLIMETRES)
	if err != nil {
		return nil, fmt.Errorf("estampar la firma: %w", err)
	}
	var withSig bytes.Buffer
	if err := api.AddWatermarks(bytes.NewReader(pdf), &withSig, pages, wm, nil); err != nil {
		return nil, fmt.Errorf("estampar la firma: %w", err)
	}

	txtDesc := fmt.Sprintf("pos:bl, off:%.3f %.3f, points:6, fillcolor:0.25 0.25 0.25, rot:0, scale:1 abs, op:1", box.X, pageH-box.CaptionY)
	tm, err := api.TextWatermark(caption, txtDesc, true, false, types.MILLIMETRES)
	if err != nil {
		return nil, fmt.Errorf("estampar la constancia: %w", err)
	}
	var out bytes.Buffer
	if err := api.AddWatermarks(bytes.NewReader(withSig.Bytes()), &out, pages, tm, nil); err != nil {
		return nil, fmt.Errorf("estampar la constancia: %w", err)
	}
	return out.Bytes(), nil
}

// RequestTTL es lo que dura el enlace de firma.
const RequestTTL = 7 * 24 * time.Hour
