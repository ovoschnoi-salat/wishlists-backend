package service

import (
	"context"
	"time"

	"backend/internal/notifications"
	"backend/internal/store"

	"github.com/rs/zerolog/log"
)

const friendNotificationTimeout = time.Second

func (s *Service) notifyFriendRequest(ctx context.Context, event notifications.FriendRequestEvent, actor store.User, recipientID int64) {
	if s.friendNotifier == nil || event == "" {
		return
	}

	// The change is committed. A disconnected HTTP caller no longer cancels delivery.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), friendNotificationTimeout)
	defer cancel()

	recipient, err := s.db.GetUser(ctx, recipientID)
	if err != nil {
		log.Warn().Str("event", string(event)).Err(err).
			Msg("GetUser for friend request notification failed")
		return
	}
	profile := notifications.Profile{
		TelegramID:    actor.ID,
		Username:      actor.Username,
		DisplayedName: actor.DisplayedName,
	}
	err = s.friendNotifier.Send(ctx, event, profile, recipient.ID, recipient.Language)
	if err != nil {
		log.Warn().Str("event", string(event)).Err(err).
			Msg("friend request notification failed")
		return
	}
}
