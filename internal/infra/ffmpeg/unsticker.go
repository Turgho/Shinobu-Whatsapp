package ffmpeg

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ConvertPNGSequenceToMP4 respeita o tempo individual dos quadros, inclusive
// a pausa final. A lista contém apenas nomes locais gerados pelo conversor.
func ConvertPNGSequenceToMP4(ctx context.Context, dir string, durations []int) ([]byte, uint32, error) {
	var list strings.Builder
	total := 0
	for i, ms := range durations {
		if ms <= 0 {
			ms = 100
		}
		total += ms
		if total > 30000 {
			return nil, 0, fmt.Errorf("animação excede 30 segundos")
		}
		fmt.Fprintf(&list, "file frame-%03d.png\noption framerate 1000\nduration %dms\n", i, ms)
	}
	if total == 0 {
		return nil, 0, fmt.Errorf("sequência sem quadros")
	}
	// O demuxer concat precisa do próximo PTS para calcular o último intervalo.
	fmt.Fprintf(&list, "file frame-%03d.png\noption framerate 1000\n", len(durations)-1)
	manifest := filepath.Join(dir, "frames.txt")
	if err := os.WriteFile(manifest, []byte(list.String()), 0600); err != nil {
		return nil, 0, fmt.Errorf("gravar lista de quadros: %w", err)
	}
	out := filepath.Join(dir, "video.mp4")
	cmd := FfmpegCmd(ctx, "-loglevel", "error", "-f", "concat", "-safe", "0", "-i", manifest,
		"-vf", "fps=30,scale=512:512:force_original_aspect_ratio=decrease:force_divisible_by=2:flags=lanczos",
		"-t", fmt.Sprintf("%dms", max(total, 34)), "-c:v", "libx264", "-threads", "2", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-y", out)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := RunLowPriority(cmd); err != nil {
		return nil, 0, fmt.Errorf("ffmpeg sequência mp4: %w: %.1024s", err, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, 0, fmt.Errorf("ler vídeo: %w", err)
	}
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return nil, 0, fmt.Errorf("ffmpeg: MP4 inválido")
	}
	return data, uint32((total + 999) / 1000), nil
}
