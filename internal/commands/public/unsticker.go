package public

import (
	"context"

	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/sticker"
	"github.com/Turgho/Shinobu-Whatsapp/internal/integration/media"
	"github.com/Turgho/Shinobu-Whatsapp/internal/integration/whatsapp"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

// UnstickerCommand converte uma figurinha de volta em imagem ou vídeo.
//   - Estática → PNG
//   - Animada → MP4 (o ffmpeg não decodifica webp animado: os frames são
//     separados com webpmux e compostos em Go antes do encode)
func (h *StickerHandlers) UnstickerCommand(
	ctx context.Context,
	client *whatsmeow.Client,
	evt *events.Message,
	_ []string,
) error {
	dl, err := media.DownloadFromEvent(ctx, client, evt, media.FilterSticker)
	if err != nil {
		h.failure("download", err)
		return whatsapp.Reply(ctx, client, evt, msgUnstickerNoMedia)
	}

	if dl.Animated {
		return h.sendAnimatedStickerAsVideo(ctx, client, evt, dl.Data)
	}

	data, err := sticker.ConvertWebPToPNG(dl.Data)
	if err != nil {
		h.failure("png", err)
		return whatsapp.Reply(ctx, client, evt, msgUnstickerFail)
	}

	uploaded, err := client.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		h.failure("upload", err)
		return whatsapp.Reply(ctx, client, evt, msgUnstickerFail)
	}

	return whatsapp.SendImage(ctx, client, evt, &uploaded, data, msgUnstickerCaption, true)
}

// sendAnimatedStickerAsVideo compõe os frames do WebP animado e envia como MP4.
func (h *StickerHandlers) sendAnimatedStickerAsVideo(
	ctx context.Context,
	client *whatsmeow.Client,
	evt *events.Message,
	webpData []byte,
) error {
	data, seconds, err := sticker.ConvertAnimatedWebPToMP4(ctx, webpData)
	if err != nil {
		h.failure("mp4", err)
		return whatsapp.Reply(ctx, client, evt, msgUnstickerFail)
	}

	uploaded, err := client.Upload(ctx, data, whatsmeow.MediaVideo)
	if err != nil {
		h.failure("upload", err)
		return whatsapp.Reply(ctx, client, evt, msgUnstickerFail)
	}

	return whatsapp.SendVideo(ctx, client, evt, &uploaded, msgUnstickerCaption, true, seconds, true)
}
