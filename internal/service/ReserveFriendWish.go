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
)

// ReserveFriendWish godoc
// @Summary		reserves friend's wish
// @Tags		Friend's Wish
// @Router		/api/user/friend/wishlist/wish/reservation/reserve [post]
// @Security	ApiKeyAuth
// @Param		wish_id query int true "Wish ID"
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 409 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success		204
func (s *Service) ReserveFriendWish(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	wishIDStr := c.Query("wish_id")
	wishID, err := strconv.ParseInt(wishIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid wish_id: %w", err))
		return
	}

	changed, err := s.changeWishParticipation(c, authData.User.ID, wishID, func(q *store.Queries) (bool, error) {
		return q.ReserveWishlistItem(c, store.ReserveWishlistItemParams{WishID: wishID, ActorID: authData.User.ID})
	})
	sendChangeResult(c, changed, err, codes.WishNotFoundErrCode)
}
