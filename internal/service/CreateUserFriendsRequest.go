package service

import (
	"backend/internal/middlewares"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// CreateUserFriendsRequest godoc
// @Summary sends a friend request or accepts an incoming request from that user
// @Tags Friends requests
// @Router /api/user/friend/request [post]
// @Security ApiKeyAuth
// @Param username query string true "Friend username"
// @Produce json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 204
func (s *Service) CreateUserFriendsRequest(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	friendUsernameStr := c.Query("username")
	var friend store.User
	var err error
	if id, err := strconv.ParseInt(friendUsernameStr, 10, 64); err == nil {
		friend, err = s.db.GetUser(c, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				subcodeErrors.SendResponse(c, http.StatusNotFound, codes.FriendNotFoundErrCode, nil)
				return
			}
			subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, fmt.Errorf("cannot get user by username: %w", err))
			return
		}
	} else {
		if authData.User.Username == friendUsernameStr {
			subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.CantSendRequestToYourselfErrCode, nil)
			return
		}

		friendUsernameStr = strings.TrimPrefix(friendUsernameStr, "@")
		friendUsernameStr = strings.ToLower(friendUsernameStr)

		friend, err = s.db.GetUserByUsername(c, friendUsernameStr)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				subcodeErrors.SendResponse(c, http.StatusNotFound, codes.FriendNotFoundErrCode, nil)
				return
			}
			subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, fmt.Errorf("cannot get user by username: %w", err))
			return
		}
	}

	if friend.ID == authData.User.ID {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.CantSendRequestToYourselfErrCode, nil)
		return
	}

	err = s.withLockedUsers(c, authData.User.ID, friend.ID, func(q *store.Queries) error {
		pair := store.CheckIfFriendsParams{UserID: authData.User.ID, FriendID: friend.ID}
		count, err := q.CheckIfFriends(c, pair)
		if err != nil || count > 0 {
			return err
		}
		accepted, err := acceptIncomingRequest(c, q, authData.User.ID, friend.ID)
		if err != nil || accepted {
			return err
		}
		outgoing := store.HasFriendsRequestParams{ActorID: authData.User.ID, OtherID: friend.ID}
		exists, err := q.HasFriendsRequest(c, outgoing)
		if err != nil || exists {
			return err
		}
		count, err = q.CreateFriendsRequest(c, store.CreateFriendsRequestParams(outgoing))
		if err == nil && count == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("sending friend request: %w", err), codes.FriendNotFoundErrCode)
		return
	}

	c.Status(http.StatusNoContent)
}
