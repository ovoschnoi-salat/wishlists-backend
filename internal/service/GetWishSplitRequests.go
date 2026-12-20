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
	"github.com/samber/lo"
)

type GetSplitRequestsResponse struct {
	SplitRequests         []Friend `json:"split_requests"`
	RequestFromUserExists bool     `json:"request_from_user_exists"`
}

// GetWishSplitRequests godoc
// @Summary returns wish split requests
// @Tags Wish
// @Router /api/user/wishlist/item/split-requests [get]
// @Security ApiKeyAuth
// @Param item_id query int true "Wishlist item ID"
// @Produce json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {object} GetSplitRequestsResponse
func (s *Service) GetWishSplitRequests(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	// Get wishlist ID from URL parameter
	wishIDStr := c.Query("item_id")
	wishID, err := strconv.ParseInt(wishIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.UnauthorizedErrCode, fmt.Errorf("invalid item_id: %w", err))
		return
	}

	splitRequests, err := readAuthorizedList(c, s.db, func(q *store.Queries) (int64, error) {
		return q.CheckWishSplitRequestsAccess(c, store.CheckWishSplitRequestsAccessParams{WishID: wishID, ActorID: authData.User.ID})
	}, (*store.Queries).GetWishSplitRequests)
	if err != nil {
		sendAccessError(c, err, codes.WishNotFoundErrCode)
		return
	}

	c.JSON(http.StatusOK, mapStoreUsersToSplitRequests(splitRequests, authData.User.ID))
}

func mapStoreUsersToSplitRequests(splitRequests []store.User, userID int64) GetSplitRequestsResponse {
	return GetSplitRequestsResponse{
		SplitRequests: mapStoreUsersToFriends(splitRequests),
		RequestFromUserExists: lo.ContainsBy(splitRequests, func(item store.User) bool {
			return item.ID == userID
		}),
	}
}
