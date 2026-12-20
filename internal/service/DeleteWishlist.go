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

// DeleteWishlist godoc
// @Summary deletes wishlist
// @Tags User
// @Router /api/user/wishlist [delete]
// @Security ApiKeyAuth
// @Accept	json
// @Param	wishlist_id	query	int	true	"Wishlist ID"
// @Produce	json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 204
func (s *Service) DeleteWishlist(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	wishlistIDRaw := c.Query("wishlist_id")
	wishlistID, err := strconv.ParseInt(wishlistIDRaw, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid wishlist_id: %w", err))
		return
	}

	err = s.withLockedUsers(c, authData.User.ID, authData.User.ID, func(q *store.Queries) error {
		count, err := q.DeleteWishlist(c, store.DeleteWishlistParams{ID: wishlistID, OwnerID: authData.User.ID})
		if err == nil && count == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	if err != nil {
		sendAccessError(c, err, codes.NotFoundErrCode)
		return
	}

	c.Status(http.StatusNoContent)
}
