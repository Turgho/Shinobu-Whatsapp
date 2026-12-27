// Package webpmux executa o binário webpmux (libwebp) para inspecionar WebP
// animado e extrair seus frames individualmente.
//
// Por quê: o ffmpeg estático empacotado (7.0.2, johnvansickle) não decodifica
// WebP animado — ele pula os chunks ANIM/ANMF e falha com "image data not
// found". O demuxer animado do FFmpeg (libavformat/webp_anim_dec.c) só entrou
// em 2026-05 e não existe nas branches de release 7.x/8.x. O caminho
// viável, portanto, é separar os frames com webpmux e compor/converter por fora.
package webpmux

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// binPath aponta para o binário (mesmo diretório ./bin do ffmpeg).
const binPath = "./bin/webpmux"

// Frame descreve um frame de um WebP animado, conforme `webpmux -info`.
type Frame struct {
	Index      int    // posição no arquivo, base 1
	Width      int    // largura do fragmento
	Height     int    // altura do fragmento
	X          int    // offset horizontal no canvas
	Y          int    // offset vertical no canvas
	DurationMS int    // duração exibida, em milissegundos
	Dispose    string // "none" ou "background"
	Blend      string // "yes" (compor com alfa) ou "no" (substituir a área)
}

// Info é o resultado de `webpmux -info`.
type Info struct {
	CanvasWidth  int
	CanvasHeight int
	Frames       []Frame
	bgARGB       uint32 // cor de fundo no formato 0xAARRGGBB
}

var (
	reCanvas  = regexp.MustCompile(`Canvas size:\s*(\d+)\s*x\s*(\d+)`)
	reFrames  = regexp.MustCompile(`Number of frames:\s*(\d+)`)
	reBGColor = regexp.MustCompile(`Background color\s*:\s*0x([0-9A-Fa-f]+)`)
	reLine    = regexp.MustCompile(
		`^\s*(\d+):\s+(\d+)\s+(\d+)\s+(\w+)\s+(\d+)\s+(\d+)\s+(\d+)\s+(\w+)\s+(\w+)\s+`)
)

// ReadInfo lê os metadados do WebP animado (canvas, frames e durações).
func ReadInfo(ctx context.Context, path string) (*Info, error) {
	out, err := run(ctx, "-info", path)
	if err != nil {
		return nil, fmt.Errorf("webpmux -info: %w: %s", err, string(out))
	}
	return parseInfo(string(out))
}

// ExtractFrame extrai o frame de índice index (base 1) para outPath.
func ExtractFrame(ctx context.Context, inPath string, index int, outPath string) error {
	out, err := run(ctx, "-get", "frame", strconv.Itoa(index), inPath, "-o", outPath)
	if err != nil {
		return fmt.Errorf("webpmux frame %d: %w: %s", index, err, string(out))
	}
	return nil
}

// run executa o webpmux e devolve a saída combinada.
func run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Pdeathsig: syscall.SIGTERM,
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, err
}

// parseInfo interpreta a saída de `webpmux -info`.
func parseInfo(out string) (*Info, error) {
	canvas, count := reCanvas.FindStringSubmatch(out), reFrames.FindStringSubmatch(out)
	if canvas == nil || count == nil {
		return nil, fmt.Errorf("webpmux: metadados de animação ausentes")
	}
	n, err := strconv.Atoi(count[1])
	if err != nil || n < 1 || n > 300 {
		return nil, fmt.Errorf("webpmux: quantidade de quadros inválida: %s", count[1])
	}
	info := &Info{Frames: make([]Frame, 0, n)}
	if _, err := fmt.Sscanf(canvas[1]+" "+canvas[2], "%d %d", &info.CanvasWidth, &info.CanvasHeight); err != nil {
		return nil, fmt.Errorf("webpmux: dimensões inválidas: %w", err)
	}
	if info.CanvasWidth <= 0 || info.CanvasHeight <= 0 {
		return nil, fmt.Errorf("webpmux: canvas vazio")
	}
	if m := reBGColor.FindStringSubmatch(out); m != nil {
		v, err := strconv.ParseUint(m[1], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("webpmux: cor inválida: %w", err)
		}
		info.bgARGB = uint32(v)
	}
	for _, line := range strings.Split(out, "\n") {
		m := reLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		f := Frame{Dispose: strings.ToLower(m[8]), Blend: strings.ToLower(m[9])}
		for i, target := range map[int]*int{1: &f.Index, 2: &f.Width, 3: &f.Height, 5: &f.X, 6: &f.Y, 7: &f.DurationMS} {
			value, err := strconv.Atoi(m[i])
			if err != nil {
				return nil, fmt.Errorf("webpmux: valor inválido: %w", err)
			}
			*target = value
		}
		if f.Index != len(info.Frames)+1 || f.Index > n || f.Width == 0 || f.Height == 0 ||
			f.X > info.CanvasWidth-f.Width || f.Y > info.CanvasHeight-f.Height ||
			(f.Dispose != "none" && f.Dispose != "background") || (f.Blend != "yes" && f.Blend != "no") {
			return nil, fmt.Errorf("webpmux: quadro %d inválido", f.Index)
		}
		info.Frames = append(info.Frames, f)
	}
	if len(info.Frames) != n {
		return nil, fmt.Errorf("webpmux: esperados %d quadros, recebidos %d", n, len(info.Frames))
	}
	return info, nil
}

// SetEXIF só substitui o original após o webpmux concluir a gravação.
func SetEXIF(ctx context.Context, path string, data []byte) error {
	file, err := os.CreateTemp("", "sticker-*.exif")
	if err != nil {
		return fmt.Errorf("webpmux: criar EXIF: %w", err)
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return fmt.Errorf("webpmux: gravar EXIF: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("webpmux: fechar EXIF: %w", err)
	}
	tmp := path + ".tmp.webp"
	defer os.Remove(tmp)
	if out, err := run(ctx, "-set", "exif", file.Name(), path, "-o", tmp); err != nil {
		return fmt.Errorf("webpmux: aplicar EXIF: %w: %.512s", err, out)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("webpmux: substituir figurinha: %w", err)
	}
	return nil
}

// Background devolve a cor de fundo do WebP. Fundo com alfa baixo vira preto
// opaco: o MP4 de saída não tem canal alfa e pixels transparentes ficariam
// com lixo visual.
func (i *Info) Background() color.RGBA {
	if i.bgARGB == 0 {
		return color.RGBA{A: 0xFF}
	}
	a := uint8(i.bgARGB >> 24)
	if a < 0x80 {
		return color.RGBA{A: 0xFF}
	}
	return color.RGBA{
		R: uint8(i.bgARGB >> 16),
		G: uint8(i.bgARGB >> 8),
		B: uint8(i.bgARGB),
		A: a,
	}
}
