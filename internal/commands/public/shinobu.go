package public

import (
	"context"
	"math/rand/v2"
	"strings"

	"github.com/Turgho/Shinobu-Whatsapp/internal/commands"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/history"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/ia"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/sticker"
	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/configs"
	"github.com/Turgho/Shinobu-Whatsapp/internal/integration/whatsapp"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
	"go.uber.org/zap"
)

func ShinobuCommand(store *history.Store, cfg *configs.Config, iaCfg *ia.Config, stickerStore *sticker.Store) commands.HandlerFunc {
	cache := &replyCache{entries: make(map[replyKey]dupEntry)}
	return func(ctx context.Context, client *whatsmeow.Client, evt *events.Message, args []string) error {
		chat := evt.Info.Chat.ToNonAD().String()
		sender := evt.Info.Sender.ToNonAD().User
		// Regra única de identidade (internal/identity): número ou JID.
		isOwner := cfg.Owner.Matches(evt.Info.Sender.ToNonAD().User, evt.Info.Sender.ToNonAD().String())
		prompt := strings.Join(args, " ")

		prompt = strings.TrimSpace(
			strings.NewReplacer("shinobu", "", "Shinobu", "").Replace(prompt),
		)

		if len(args) == 0 || prompt == "" {
			return whatsapp.Reply(ctx, client, evt, "Hmph... fala logo, tolo.")
		}

		mentions := []string{}
		if ext := evt.Message.GetExtendedTextMessage(); ext != nil {
			mentions = ext.GetContextInfo().GetMentionedJID()
		}

		key := replyKey{chat, evt.Info.Sender.ToNonAD().String(), evt.Info.ID}
		if cached, ok := cache.get(key); ok {
			return sendShinobuReply(ctx, client, evt, cached.answer, cached.usedSearch, mentions,
				stickerStore, cfg.Bot.NormalStickerChance, cfg.Bot.NormalStickerBlacklist)
		}

		if iaCfg == nil {
			return whatsapp.Reply(ctx, client, evt, msgShinobuFail)
		}
		if err := store.Save(ctx, chat, sender, prompt); err != nil && iaCfg.Log != nil {
			iaCfg.Log.Warn("Falha ao guardar pergunta", zap.Error(err))
		}

		// Extrai fatos sobre o usuário e salva na memória persistente.
		if store.UserMemory != nil {
			for key, value := range history.ExtractFactsFromPrompt(prompt) {
				if err := store.UserMemory.SaveFact(ctx, chat, sender, key, value); err != nil && iaCfg.Log != nil {
					iaCfg.Log.Warn("Falha ao guardar fato", zap.Error(err))
				}
			}
		}

		answer, usedSearch, err := ia.AskIA(ctx, iaCfg, chat, prompt, isOwner, sender, store)
		if err != nil {
			return whatsapp.Reply(ctx, client, evt, msgShinobuFail)
		}

		if err := store.Save(ctx, chat, history.AssistantSenderName, answer); err != nil && iaCfg.Log != nil {
			iaCfg.Log.Warn("Falha ao guardar resposta", zap.Error(err))
		}
		cache.set(key, answer, usedSearch)

		return sendShinobuReply(ctx, client, evt, answer, usedSearch, mentions,
			stickerStore, cfg.Bot.NormalStickerChance, cfg.Bot.NormalStickerBlacklist)
	}
}

// sendShinobuReply envia a resposta de texto e, se aplicável, anexa figurinha.
// Se usedSearch for true, envia smart_ruby. Caso contrário, sorteará um sticker
// aleatório com base na chance configurada em stickerChance.
func sendShinobuReply(ctx context.Context, client *whatsmeow.Client, evt *events.Message, answer string, usedSearch bool, mentions []string, stickerStore *sticker.Store, stickerChance float64, stickerBlacklist []string) error {
	if len(mentions) > 0 {
		if err := whatsapp.ReplyWithMentions(ctx, client, evt, answer, mentions); err != nil {
			return err
		}
	} else {
		if err := whatsapp.Reply(ctx, client, evt, answer); err != nil {
			return err
		}
	}
	if usedSearch {
		_ = sticker.Send(ctx, client, evt, "smart_ruby", false, stickerStore)
	} else if chosen, ok := pickRandomSticker(stickerStore.List(), stickerBlacklist); ok {
		//nolint:gosec // rand para seleção casual de sticker
		if rand.Float64() <= stickerChance {
			_ = sticker.Send(ctx, client, evt, chosen, false, stickerStore)
		}
	}
	return nil
}
