package cmssync

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/cms"
	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
)

// BotDMChatID: chatId cua hoi thoai rieng (bot, user) — dm_<botActorId>_<actorId>,
// vd dm_b_1_u_106 (CHAT_SERVICE_UI_API.md 3.4).
func BotDMChatID(botID int64, actorID string) string {
	return fmt.Sprintf("dm_b_%d_%s", botID, actorID)
}

// EnsureBotDM tra hoi thoai rieng giua bot CMS va user, tao neu chua co.
//
// Khac nhom Web: CMS khong day nhom nay qua PUT /groups — Chat tu tao khi bot
// nhan lan dau (POST /bot/v1/dm/messages). Chi co 1 thanh vien la user; bot
// khong phai user cua Chat (tin bot luu bot_sender).
func (s *Service) EnsureBotDM(ctx context.Context, user *domain.User, botID int64, botName string) (*domain.Conversation, error) {
	if user == nil || user.ActorID == "" {
		return nil, apperr.Invalid("invalid_request", "Thieu actorId")
	}
	if botID <= 0 {
		return nil, apperr.Invalid("bot_required", "Thieu bot.id")
	}
	botName = strings.TrimSpace(botName)

	systemID, err := s.systemUserID(ctx)
	if err != nil {
		return nil, err
	}

	chatID := BotDMChatID(botID, user.ActorID)
	in := func() *domain.Conversation {
		id := chatID
		return &domain.Conversation{
			ExternalID: &id,
			Type:       domain.ConversationGroup,
			Name:       botName, // rong = giu ten dang luu
			CMSInfo:    domain.JSONMap{"type": cms.GroupTypeDM, "botId": botID},
			CreatedBy:  systemID,
		}
	}
	conv, changed, err := s.store.Conversations().UpsertFromCMS(ctx, in())
	if err != nil {
		// Hai tin dau tien toi cung luc: request kia vua tao xong -> lan nay la cap nhat.
		conv, changed, err = s.store.Conversations().UpsertFromCMS(ctx, in())
		if err != nil {
			return nil, err
		}
	}

	members, err := s.store.Conversations().ListMemberUserIDs(ctx, conv.ID)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(members, user.ID) || len(members) != 1 {
		if err := s.store.Conversations().ReplaceMembers(ctx, conv.ID, []domain.ConversationMember{
			{UserID: user.ID, Role: domain.MemberNormal},
		}); err != nil {
			return nil, err
		}
		s.log.Info("tao chat rieng voi bot", "chat_id", chatID, "actor_id", user.ActorID)
		s.publishReload(ctx, conv, union(members, []uuid.UUID{user.ID}), "group.members_changed")
	} else if changed {
		s.publishReload(ctx, conv, members, "group.updated")
	}
	return conv, nil
}
