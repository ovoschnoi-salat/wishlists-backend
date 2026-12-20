package service

import (
	"backend/internal/middlewares"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type CreateWishlistRequest struct {
	Title               string              `json:"title"`
	Description         string              `json:"description"`
	IsPrivate           bool                `json:"is_private"`
	UsersWithAccess     []int64             `json:"users_with_access"`
	SplitRequestPrivacy SplitRequestPrivacy `json:"split_request_privacy"`
}

// CreateWishlist godoc
// @Summary creates wishlist
// @Tags User
// @Router /api/user/wishlist [post]
// @Security ApiKeyAuth
// @Accept	json
// @Produce	json
// @Param	wishlist	body	CreateWishlistRequest	true	"request body"
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {object} Wishlist
func (s *Service) CreateWishlist(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	req := new(CreateWishlistRequest)
	err := c.ShouldBindJSON(req)
	if err != nil {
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
		wishlist, err = q.CreateWishlist(c, store.CreateWishlistParams{
			OwnerID: authData.User.ID, Title: req.Title, Description: req.Description,
			IsPrivate: req.IsPrivate, SplitRequestPrivacy: splitRequestPrivacy,
		})
		if err != nil {
			return err
		}
		return replaceWishlistFriendAccess(c, q, wishlist, req.UsersWithAccess)
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("creating wishlist: %w", err), codes.NotFoundErrCode)
		return
	}

	c.JSON(http.StatusOK, mapStoreWishlistToWishlist(wishlist))
}

func mapSplitRequestPrivacyToStoreSplitRequestPrivacy(splitRequestPrivacy SplitRequestPrivacy) (store.SplitRequestPrivacy, error) {
	switch splitRequestPrivacy {
	case SplitRequestPrivacyInvisibleToOwner:
		return store.SplitRequestPrivacyInvisibleToOwner, nil
	case SplitRequestPrivacyVisibleToOwner:
		return store.SplitRequestPrivacyVisibleToOwner, nil
	default:
		return "", errors.New("invalid split request privacy: " + string(splitRequestPrivacy))
	}
}
