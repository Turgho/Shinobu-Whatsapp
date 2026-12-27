package music

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/ffmpeg"
)

// PrepareTrack produz um documento OGG com nome e miniatura opcional.
// A entrada usa arquivo para permitir busca em M4A com índice no fim.
func PrepareTrack(ctx context.Context, audio []byte, ext, query string) ([]byte, string, []byte, error) {
	path, err := writeTempFile("audio", ext, audio)
	if err != nil {
		return nil, "", nil, fmt.Errorf("preparar áudio: %w", err)
	}
	defer os.Remove(path)
	name := strings.TrimSpace(query)
	if name == "" || strings.Contains(name, "://") {
		name = "audio"
	}
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == '/' || r == '\\' {
			return '-'
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 60 {
		name = string(runes[:60])
	}
	var args []string
	if name != "audio" {
		args = append(args, "-metadata", "title="+cleanTrackTitle(name))
		if artist := extractArtist(name); artist != "" {
			args = append(args, "-metadata", "artist="+artist)
		}
	}
	data, err := encodeOpus(ctx, path, args...)
	if err != nil {
		return nil, "", nil, err
	}
	return data, name + ".ogg", extractCoverArt(ctx, path), nil
}

// encodeOpus usa os mesmos parâmetros em documentos e efeitos de voz.
func encodeOpus(ctx context.Context, input string, options ...string) ([]byte, error) {
	args := []string{"-loglevel", "error", "-i", input, "-map", "0:a:0", "-vn"}
	args = append(args, options...)
	args = append(args, "-c:a", "libopus", "-b:a", "64k", "-ar", "48000", "-ac", "1", "-f", "ogg", "pipe:1")
	cmd := ffmpeg.FfmpegCmd(ctx, args...)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := ffmpeg.RunLowPriority(cmd); err != nil {
		return nil, fmt.Errorf("ffmpeg opus: %w: %.512s", err, stderr.String())
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("OggS")) {
		return nil, fmt.Errorf("ffmpeg: OGG inválido")
	}
	return out.Bytes(), nil
}

// extractCoverArt é opcional. Sem capa, o documento continua válido.
func extractCoverArt(ctx context.Context, path string) []byte {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := ffmpeg.FfmpegCmd(ctx, "-loglevel", "error", "-i", path, "-an", "-vf", "scale=240:240:force_original_aspect_ratio=decrease", "-vcodec", "mjpeg", "-vframes", "1", "-f", "image2pipe", "pipe:1")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := ffmpeg.RunLowPriority(cmd); err != nil {
		return nil
	}
	return out.Bytes()
}

// writeTempFile cria um arquivo temporário `/tmp/<pattern>-<rand>.<ext>`
// com os dados. Único ponto de criação de temp de áudio/capa do pacote.
func writeTempFile(pattern, ext string, data []byte) (string, error) {
	f, err := os.CreateTemp("", pattern+"-*."+ext)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("fechar áudio: %w", err)
	}
	return f.Name(), nil
}

// extractArtist tenta separar "artista - música" de uma query.
func extractArtist(query string) string {
	parts := strings.SplitN(query, " - ", 2)
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0])
	}
	parts = strings.SplitN(query, " – ", 2) // en dash
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0])
	}
	return ""
}

// cleanTrackTitle retorna só o título da música, sem o artista.
func cleanTrackTitle(query string) string {
	for _, sep := range []string{" - ", " – "} {
		parts := strings.SplitN(query, sep, 2)
		if len(parts) == 2 {
			return strings.TrimSpace(parts[1])
		}
	}
	return strings.TrimSpace(query)
}
