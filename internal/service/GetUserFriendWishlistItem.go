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

// GetUserFriendWishlistItem godoc
// @Summary returns friend wishlist item
// @Tags Friends
// @Router /api/user/friend/wishlist/item [get]
// @Security ApiKeyAuth
// @Param wish_id query int true "Wish ID"
// @Produce json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {object} FriendWishlistItem
func (s *Service) GetUserFriendWishlistItem(c *gin.Context) {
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

	item, err := s.db.GetGuestWish(c, store.GetGuestWishParams{WishID: wishID, ActorID: authData.User.ID})
	if err != nil {
		sendAccessError(c, err, codes.WishNotFoundErrCode)
		return
	}

	c.JSON(http.StatusOK, mapStoreWishlistItemToFriendWishlistItem(item, authData.User.ID))
}
