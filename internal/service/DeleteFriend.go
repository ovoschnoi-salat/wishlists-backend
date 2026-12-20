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
	"github.com/jackc/pgx/v5/pgtype"
)

// DeleteFriend godoc
// @Summary removes a friend and revokes both users' wishlist access and gift participation
// @Tags Friends
// @Router /api/user/friend [delete]
// @Security ApiKeyAuth
// @Accept	json
// @Param	friend_id	query	int	true	"Friend ID"
// @Produce	json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 204
func (s *Service) DeleteFriend(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	friendIDRaw := c.Query("friend_id")
	friendID, err := strconv.ParseInt(friendIDRaw, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid friend_id: %w", err))
		return
	}

	actorID := authData.User.ID
	err = s.withLockedUsers(c, actorID, friendID, func(q *store.Queries) error {
		count, err := q.DeleteFriendship(c, store.DeleteFriendshipParams{UserID: actorID, FriendID: friendID})
		if err != nil {
			return err
		}
		if count == 0 {
			return pgx.ErrNoRows
		}
		if friendID == actorID {
			return nil
		}
		if _, err := q.ResetWishlistItemsReservationsForFriend(c, store.ResetWishlistItemsReservationsForFriendParams{
			OwnerID: friendID, ReservedBy: pgtype.Int8{Int64: actorID, Valid: true},
		}); err != nil {
			return err
		}
		if _, err := q.ResetWishlistItemsSplitRequestsForFriend(c, store.ResetWishlistItemsSplitRequestsForFriendParams{
			OwnerID: friendID, UserID: actorID,
		}); err != nil {
			return err
		}
		return q.DeleteUserFromAccessLists(c, store.DeleteUserFromAccessListsParams{ActorID: actorID, OtherID: friendID})
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("deleting friendship: %w", err), codes.FriendNotFoundErrCode)
		return
	}

	c.Status(http.StatusNoContent)
}
