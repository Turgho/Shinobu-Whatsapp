package music

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/ffmpeg"
)

func TestOpusPipeline(t *testing.T) {
	t.Chdir("../../..")
	if _, err := os.Stat("bin/ffmpeg"); err != nil {
		t.Skip("ffmpeg ausente")
	}
	ctx := context.Background()
	wav, err := ffmpeg.FfmpegCmd(ctx, "-f", "lavfi", "-i", "sine=frequency=220:duration=0.3", "-f", "wav", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	track, name, thumb, err := PrepareTrack(ctx, wav, "wav", "Teste - Tom")
	if err != nil || name != "Teste - Tom.ogg" || len(thumb) > 0 || !bytes.Contains(track, []byte("OpusHead")) {
		t.Fatalf("nome=%q capa=%d erro=%v", name, len(thumb), err)
	}
	for effect := range Effects {
		audio, err := Apply(ctx, wav, ".wav", effect, IntensityMedium)
		if err != nil || !bytes.Contains(audio, []byte("OpusHead")) {
			t.Errorf("%s: %v", effect, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, _, err := PrepareTrack(canceled, wav, "wav", ""); err == nil {
		t.Error("cancelamento ignorado")
	}
}
