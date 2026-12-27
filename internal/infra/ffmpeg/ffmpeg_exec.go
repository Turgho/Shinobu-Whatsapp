package ffmpeg

import (
	"context"
	"os/exec"
)

// ffmpegCmd cria o exec.Cmd para o ffmpeg.
func FfmpegCmd(ctx context.Context, args ...string) *exec.Cmd {
	args = append([]string{"-nostdin", "-hide_banner", "-filter_threads", "2", "-threads", "2"}, args...)
	return exec.CommandContext(ctx, "./bin/ffmpeg", args...)
}
