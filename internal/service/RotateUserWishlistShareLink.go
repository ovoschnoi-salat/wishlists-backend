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
	"github.com/jackc/pgx/v5/pgtype"
)

type RotateWishlistShareLinkResponse struct {
	ShareUUID string `json:"share_uuid" format:"uuid"`
}

// RotateUserWishlistShareLink godoc
// @Summary replaces the share link for a wishlist owned by the caller
// @Description The previous link expires immediately. Users who already gained access keep it. Each successful request generates a new UUID.
// @Tags User
// @Router /api/user/wishlist/share/rotate [post]
// @Security ApiKeyAuth
// @Produce json
// @Param wishlist_id query int true "Wishlist ID"
// @Success 200 {object} RotateWishlistShareLinkResponse
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
func (s *Service) RotateUserWishlistShareLink(c *gin.Context) {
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

	ownerID := authData.User.ID
	var link pgtype.UUID
	err = s.withLockedUsers(c, ownerID, ownerID, func(q *store.Queries) error {
		var err error
		link, err = q.RotateWishlistShareLink(c, store.RotateWishlistShareLinkParams{
			ListID: wishlistID, OwnerID: ownerID,
		})
		return err
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("rotating wishlist share link: %w", err), codes.NotFoundErrCode)
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, RotateWishlistShareLinkResponse{ShareUUID: link.String()})
}
