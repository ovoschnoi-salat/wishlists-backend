package service

import (
	"backend/internal/middlewares"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// DenyUserIncomingFriendsRequest godoc
// @Summary denies an incoming friend request
// @Tags Friends requests
// @Router /api/user/friend/request/deny [post]
// @Security ApiKeyAuth
// @Param friend_id query int true "Friend ID"
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 204
func (s *Service) DenyUserIncomingFriendsRequest(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	friendIDStr := c.Query("friend_id")
	friendID, err := strconv.ParseInt(friendIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid friend_id: %w", err))
		return
	}

	err = s.withLockedUsers(c, authData.User.ID, friendID, func(q *store.Queries) error {
		count, err := q.DenyFriendsRequest(c, store.DenyFriendsRequestParams{UserIDFrom: friendID, UserIDTo: authData.User.ID})
		if err == nil && count == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("denying friend request: %w", err), codes.FriendNotFoundErrCode)
		return
	}

	c.Status(http.StatusNoContent)
}
