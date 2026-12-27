package sticker

import (
	"bytes"
	"fmt"
	"image/png"

	"golang.org/x/image/webp"
)

// ConvertWebPToPNG decodifica a figurinha estática sem disco ou subprocessos.
func ConvertWebPToPNG(data []byte) ([]byte, error) {
	cfg, err := webp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("ler dimensões da figurinha: %w", err)
	}
	if cfg.Width > maxCanvasDim || cfg.Height > maxCanvasDim {
		return nil, fmt.Errorf("figurinha grande demais (%dx%d)", cfg.Width, cfg.Height)
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decodificar figurinha: %w", err)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("codificar PNG: %w", err)
	}
	return out.Bytes(), nil
}
