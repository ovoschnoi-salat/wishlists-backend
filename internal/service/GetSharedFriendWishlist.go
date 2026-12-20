package service

import (
	"backend/internal/middlewares"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// GetSharedWishlist godoc
// @Summary returns shared wishlist
// @Tags Friends
// @Router /api/shared/wishlist [get]
// @Security ApiKeyAuth
// @Param wishlist_uuid query string true "Wishlist UUID"
// @Produce json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {object} FriendWishlist
func (s *Service) GetSharedWishlist(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	wishlistUUIDStr := c.Query("wishlist_uuid")
	wishlistUUID, err := uuid.Parse(wishlistUUIDStr)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid wishlist_uuid: %w", err))
		return
	}

	link := UUIDToPgUUID(wishlistUUID)
	ownerID, err := s.db.GetSharedWishlistOwner(c, link)
	if err != nil {
		sendAccessError(c, err, codes.NotFoundErrCode)
		return
	}

	var wishlist store.Wishlist
	err = s.withLockedUsers(c, authData.User.ID, ownerID, func(q *store.Queries) error {
		var err error
		wishlist, err = q.GetSharedWishlist(c, link)
		if err != nil {
			return err
		}
		return q.GrantSharedWishlistAccess(c, store.GrantSharedWishlistAccessParams{
			ActorID: authData.User.ID, ListID: wishlist.ID, ShareUuid: link,
		})
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("opening shared wishlist: %w", err), codes.NotFoundErrCode)
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, mapStoreWishlistToFriendWishlist(wishlist))
}

func UUIDToPgUUID(uuid uuid.UUID) pgtype.UUID {
	return pgtype.UUID{
		Bytes: uuid,
		Valid: true,
	}
}
