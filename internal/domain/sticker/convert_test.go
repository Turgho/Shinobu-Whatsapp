package sticker

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/ffmpeg"
	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/webpmux"
)

func TestStickerRoundTrip(t *testing.T) {
	chdirRoot(t, binAvailable(t))
	dir := t.TempDir()
	data, err := os.ReadFile(geraCor(t, dir, "blue", "300x200", 80))
	if err != nil {
		t.Fatal(err)
	}
	sticker, err := ConvertToWebP(context.Background(), data, ".webp", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(sticker) > 100<<10 {
		t.Fatalf("figurinha estática com %d bytes", len(sticker))
	}
	if !bytes.Contains(sticker, []byte("sticker-pack-name")) {
		t.Fatal("EXIF ausente")
	}
	image, err := ConvertWebPToPNG(sticker)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(image))
	if err != nil || cfg.Width != 512 || cfg.Height != 512 {
		t.Fatalf("config=%v erro=%v", cfg, err)
	}
	if _, err := ConvertWebPToPNG([]byte("inválido")); err == nil {
		t.Fatal("aceitou lixo")
	}
}

func TestAnimatedStickerLimit(t *testing.T) {
	chdirRoot(t, binAvailable(t))
	for _, tc := range []struct {
		source  string
		fullFPS bool
	}{{"testsrc=s=160x120:d=12:rate=12", true}, {"testsrc2=s=512x512:d=12:rate=12,drawgrid=w=19:h=17:t=2:c=white", false}} {
		t.Run(tc.source, func(t *testing.T) {
			dir := t.TempDir()
			ctx := context.Background()
			src := filepath.Join(dir, "video.mp4")
			if out, err := ffmpeg.FfmpegCmd(ctx, "-f", "lavfi", "-i", tc.source, "-c:v", "libx264", src).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			data, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			result, err := ConvertToWebP(ctx, data, ".mp4", true)
			if err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(dir, "anim.webp")
			if err := os.WriteFile(dst, result, 0600); err != nil {
				t.Fatal(err)
			}
			info, err := webpmux.ReadInfo(ctx, dst)
			if err != nil {
				t.Fatal(err)
			}
			duration := 0
			for _, frame := range info.Frames {
				duration += frame.DurationMS
			}
			t.Logf("quadros=%d tamanho=%d duração=%d ms", len(info.Frames), len(result), duration)
			if duration != 10000 || len(result) > 500<<10 || len(info.Frames) > 100 || (len(info.Frames) == 100) != tc.fullFPS {
				t.Errorf("quadros=%d tamanho=%d", len(info.Frames), len(result))
			}
		})
	}
}
