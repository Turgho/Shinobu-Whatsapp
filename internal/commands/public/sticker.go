package public

import (
	"context"
	"time"

	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/sticker"
	"github.com/Turgho/Shinobu-Whatsapp/internal/integration/media"
	"github.com/Turgho/Shinobu-Whatsapp/internal/integration/whatsapp"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
	"go.uber.org/zap"
)

// StickerHandlers compartilha o logger das operações de mídia.
type StickerHandlers struct{ log *zap.Logger }

func NewStickerHandlers(log *zap.Logger) *StickerHandlers { return &StickerHandlers{log: log} }

func (h *StickerHandlers) failure(stage string, err error) {
	h.log.Warn("Falha ao processar figurinha", zap.String("etapa", stage), zap.Error(err))
}

func (h *StickerHandlers) convert(ctx context.Context, dl *media.Media) ([]byte, error) {
	start := time.Now()
	data, err := sticker.ConvertToWebP(ctx, dl.Data, dl.Ext, dl.Animated)
	if err != nil {
		h.failure("webp", err)
	} else {
		h.log.Debug("Figurinha convertida", zap.Bool("animada", dl.Animated), zap.Int("entrada_bytes", len(dl.Data)), zap.Int("saida_bytes", len(data)), zap.Duration("duracao", time.Since(start)))
	}
	return data, err
}

// StickerCommand converte uma imagem ou vídeo em figurinha.
//   - Envie uma imagem ou vídeo com a legenda "!sticker"
//   - Ou responda a uma mensagem de mídia com "!sticker"
func (h *StickerHandlers) StickerCommand(ctx context.Context, client *whatsmeow.Client, evt *events.Message, args []string) error {
	if err := whatsapp.Reply(ctx, client, evt, "⏳ Processando sua figurinha..."); err != nil {
		h.failure("aviso", err)
	}

	dl, err := media.DownloadFromEvent(ctx, client, evt, media.FilterVisual)
	if err != nil {
		h.failure("download", err)
		return whatsapp.Reply(ctx, client, evt, msgNoMediaForSticker)
	}

	webp, err := h.convert(ctx, dl)
	if err != nil {
		return whatsapp.Reply(ctx, client, evt, msgConvertStickerFail)
	}

	uploaded, err := client.Upload(ctx, webp, whatsmeow.MediaImage)
	if err != nil {
		h.failure("upload", err)
		return whatsapp.Reply(ctx, client, evt, msgSendStickerFail)
	}

	if err := whatsapp.SendSticker(ctx, client, evt, &uploaded, dl.Animated, true); err != nil {
		h.failure("envio", err)
		return whatsapp.Reply(ctx, client, evt, msgSendStickerFail)
	}

	return nil
}
