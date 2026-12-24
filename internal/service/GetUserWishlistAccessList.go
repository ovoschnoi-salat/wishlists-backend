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

type WishlistAccessList struct {
	UsersWithAccess     []Friend `json:"users_with_access"`
	UsersWithLinkAccess []Friend `json:"users_with_link_access"`
}

// GetUserWishlistAccessList godoc
// @Summary returns wishlist access list
// @Tags User
// @Router /api/user/wishlist/access [get]
// @Security ApiKeyAuth
// @Param wishlist_id query int true "Wishlist ID"
// @Produce json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {object} WishlistAccessList
func (s *Service) GetUserWishlistAccessList(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	wishlistIDStr := c.Query("wishlist_id")
	wishlistID, err := strconv.ParseInt(wishlistIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid wishlist_id: %w", err))
		return
	}

	rows, err := readAuthorizedList(c, s.db, func(q *store.Queries) (int64, error) {
		return q.CheckWishlistOwnership(c, store.CheckWishlistOwnershipParams{ListID: wishlistID, ActorID: authData.User.ID})
	}, (*store.Queries).GetWishlistAccessList)
	if err != nil {
		sendAccessError(c, fmt.Errorf("getting wishlist access: %w", err), codes.NotFoundErrCode)
		return
	}
	access := WishlistAccessList{
		UsersWithAccess:     []Friend{},
		UsersWithLinkAccess: []Friend{},
	}
	for _, row := range rows {
		profile := mapStoreUserToFriend(row.User)
		if row.IsLinkAccess {
			access.UsersWithLinkAccess = append(access.UsersWithLinkAccess, profile)
		} else {
			access.UsersWithAccess = append(access.UsersWithAccess, profile)
		}
	}
	c.JSON(http.StatusOK, access)
}
