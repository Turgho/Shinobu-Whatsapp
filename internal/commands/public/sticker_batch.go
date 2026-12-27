package public

import (
	"context"
	"fmt"

	"github.com/Turgho/Shinobu-Whatsapp/internal/integration/media"
	"github.com/Turgho/Shinobu-Whatsapp/internal/integration/whatsapp"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

// StickerAlbumCommand processa múltiplos itens de um album (imagens/vídeos)
// e envia uma figurinha para cada. Chamado pelo AlbumCoordinator quando o
// comando !sticker é usado em um album.
func (h *StickerHandlers) StickerAlbumCommand(ctx context.Context, client *whatsmeow.Client, items []*events.Message, args []string) error {
	if len(items) == 0 {
		return nil
	}
	if err := whatsapp.Reply(ctx, client, items[0], fmt.Sprintf("⏳ Processando %d figurinhas do album...", len(items))); err != nil {
		h.failure("aviso", err)
	}

	var ok, fail int
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		dl, err := media.DownloadFromEvent(ctx, client, item, media.FilterVisual)
		if err != nil {
			h.failure("download", err)
			fail++
			continue
		}

		webp, err := h.convert(ctx, dl)
		if err != nil {
			fail++
			continue
		}

		uploaded, err := client.Upload(ctx, webp, whatsmeow.MediaImage)
		if err != nil {
			h.failure("upload", err)
			fail++
			continue
		}

		if err := whatsapp.SendSticker(ctx, client, item, &uploaded, dl.Animated, false); err != nil {
			h.failure("envio", err)
			fail++
			continue
		}
		ok++
	}

	if fail > 0 && ok > 0 {
		return whatsapp.Reply(ctx, client, items[0],
			fmt.Sprintf("✅ %d figurinha(s) pronta(s). ⚠️ %d falharam.", ok, fail))
	} else if fail > 0 {
		return whatsapp.Reply(ctx, client, items[0],
			"Não consegui processar nenhuma mídia do album. Verifique se são imagens ou vídeos.")
	}

	return nil
}
