package service

import (
	"backend/internal/middlewares"
	"backend/internal/notifications"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// AcceptUserIncomingFriendsRequest godoc
// @Summary accepts an incoming friend request
// @Tags Friends requests
// @Router /api/user/friend/request/accept [post]
// @Security ApiKeyAuth
// @Param friend_id query int true "Friend ID"
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 204
func (s *Service) AcceptUserIncomingFriendsRequest(c *gin.Context) {
	actor, authorized := middlewares.GetUserDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	friendIDStr := c.Query("friend_id")
	friendID, err := strconv.ParseInt(friendIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid friend ID: %w", err))
		return
	}

	var event notifications.FriendRequestEvent
	err = s.withLockedUsers(c, actor.ID, friendID, func(q *store.Queries) error {
		var alreadyFriends bool
		if s.friendNotifier != nil {
			count, err := q.CheckIfFriends(c, store.CheckIfFriendsParams{UserID: actor.ID, FriendID: friendID})
			if err != nil {
				return err
			}
			alreadyFriends = count > 0
		}
		accepted, err := acceptIncomingRequest(c, q, actor.ID, friendID)
		if err != nil {
			return err
		}
		if !accepted {
			return pgx.ErrNoRows
		}
		if !alreadyFriends {
			event = notifications.FriendRequestAccepted
		}
		return nil
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("accepting friend request: %w", err), codes.FriendNotFoundErrCode)
		return
	}

	s.notifyFriendRequest(c.Request.Context(), event, actor, friendID)
	c.Status(http.StatusNoContent)
}
