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

type UpdateWishlistRequest struct {
	CreateWishlistRequest
	UsersWithLinkAccess []int64 `json:"users_with_link_access"`
}

// UpdateUserWishlist godoc
// @Summary updates wishlist and its access grants
// @Description For a private wishlist, an omitted users_with_access preserves friend grants and an empty array clears them.
// @Description An optional users_with_link_access array retains only the listed existing link grants. Omit it to preserve all link grants.
// @Tags User
// @Router /api/user/wishlist [patch]
// @Security ApiKeyAuth
// @Accept	json
// @Param	wishlist_id	query	int						true	"Wishlist ID"
// @Param	wishlist	body	UpdateWishlistRequest	true	"request body"
// @Produce	json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {object} Wishlist
func (s *Service) UpdateUserWishlist(c *gin.Context) {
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

	req := new(UpdateWishlistRequest)
	if err := c.ShouldBindJSON(req); err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, err)
		return
	}

	splitRequestPrivacy, err := mapSplitRequestPrivacyToStoreSplitRequestPrivacy(req.SplitRequestPrivacy)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, err)
		return
	}

	var wishlist store.Wishlist
	err = s.withLockedUsers(c, authData.User.ID, authData.User.ID, func(q *store.Queries) error {
		var err error
		wishlist, err = q.UpdateWishlist(c, store.UpdateWishlistParams{
			ID: wishlistID, OwnerID: authData.User.ID, Title: req.Title, Description: req.Description,
			IsPrivate: req.IsPrivate, SplitRequestPrivacy: splitRequestPrivacy,
		})
		if err != nil {
			return err
		}
		if req.UsersWithAccess != nil || !wishlist.IsPrivate {
			if err := replaceWishlistFriendAccess(c, q, wishlist, req.UsersWithAccess); err != nil {
				return err
			}
		}
		if req.UsersWithLinkAccess == nil {
			return nil
		}
		return q.RevokeWishlistLinkAccess(c, store.RevokeWishlistLinkAccessParams{
			ListID: wishlist.ID, KeepUserIds: req.UsersWithLinkAccess,
		})
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("updating wishlist: %w", err), codes.NotFoundErrCode)
		return
	}

	c.JSON(http.StatusOK, mapStoreWishlistToWishlist(wishlist))
}
