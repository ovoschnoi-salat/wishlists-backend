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

// DeleteUserWishlistLinkAccess godoc
// @Summary revokes one user's link access to a wishlist owned by the caller
// @Description Revoking the grant clears the user's reservations and split requests in this wishlist. Opening the current share link can grant access again.
// @Tags User
// @Router /api/user/wishlist/access/link [delete]
// @Security ApiKeyAuth
// @Param wishlist_id query int true "Wishlist ID"
// @Param user_id query int true "ID of the user whose link access is revoked"
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 204
func (s *Service) DeleteUserWishlistLinkAccess(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	wishlistID, err := strconv.ParseInt(c.Query("wishlist_id"), 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid wishlist_id: %w", err))
		return
	}
	userID, err := strconv.ParseInt(c.Query("user_id"), 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid user_id: %w", err))
		return
	}

	err = s.withLockedUsers(c, authData.User.ID, authData.User.ID, func(q *store.Queries) error {
		count, err := q.RevokeWishlistLinkAccess(c, store.RevokeWishlistLinkAccessParams{
			ListID: wishlistID, OwnerID: authData.User.ID, TargetUserID: pgtype.Int8{Int64: userID, Valid: true},
		})
		if err == nil && count == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("deleting wishlist link access: %w", err), codes.NotFoundErrCode)
		return
	}

	c.Status(http.StatusNoContent)
}
