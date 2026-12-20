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

// DeleteWishSplitRequest godoc
// @Summary		deletes the user's own split request
// @Tags		Friend's Wish
// @Router		/api/user/friend/wishlist/wish/split-request [delete]
// @Security	ApiKeyAuth
// @Param		wish_id	query	int	true	"Wish ID"
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success	204
func (s *Service) DeleteWishSplitRequest(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	wishIDStr := c.Query("wish_id")
	wishID, err := strconv.ParseInt(wishIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid wish ID: %w", err))
		return
	}

	count, err := s.db.DeleteWishSplitRequest(c, store.DeleteWishSplitRequestParams{WishID: wishID, UserID: authData.User.ID})
	if err == nil && count == 0 {
		err = pgx.ErrNoRows
	}
	if err != nil {
		sendAccessError(c, err, codes.WishNotFoundErrCode)
		return
	}

	c.Status(http.StatusNoContent)
}
