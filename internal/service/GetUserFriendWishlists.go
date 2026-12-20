package service

import (
	"backend/internal/middlewares"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type FriendWishlist struct {
	ID                  int64               `json:"id"`
	Title               string              `json:"title"`
	Description         string              `json:"description"`
	IsPrivate           bool                `json:"is_private"`
	SplitRequestPrivacy SplitRequestPrivacy `json:"split_request_privacy"`
}

// GetUserFriendWishlists godoc
// @Summary returns user's friend wishlists
// @Tags Friends
// @Router /api/user/friend/wishlists [get]
// @Security ApiKeyAuth
// @Param friend_id query int true "Friend ID"
// @Produce json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {array} FriendWishlist
func (s *Service) GetUserFriendWishlists(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	friendIDStr := c.Query("friend_id")
	friendID, err := strconv.ParseInt(friendIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.InvalidRequestParametersErrCode, fmt.Errorf("invalid friend_id: %w", err))
		return
	}

	wishlists, err := readAuthorizedList(c, s.db, func(q *store.Queries) (int64, error) {
		return q.CheckFriendWishlistCollectionAccess(c, store.CheckFriendWishlistCollectionAccessParams{
			OwnerID: friendID, ActorID: authData.User.ID,
		})
	}, func(q *store.Queries, ctx context.Context, ownerID int64) ([]store.Wishlist, error) {
		return q.GetFriendWishlists(ctx, store.GetFriendWishlistsParams{OwnerID: ownerID, ActorID: authData.User.ID})
	})
	if err != nil {
		sendAccessError(c, fmt.Errorf("getting friend wishlists: %w", err), codes.FriendNotFoundErrCode)
		return
	}

	c.JSON(http.StatusOK, mapStoreWishlistsToFriendWishlists(wishlists))
}

func mapStoreWishlistToFriendWishlist(wishlist store.Wishlist) FriendWishlist {
	return FriendWishlist{
		ID:                  wishlist.ID,
		Title:               wishlist.Title,
		Description:         wishlist.Description,
		IsPrivate:           wishlist.IsPrivate,
		SplitRequestPrivacy: mapStoreSplitRequestPrivacyToSplitRequestPrivacy(wishlist.SplitRequestPrivacy),
	}
}

func mapStoreWishlistsToFriendWishlists(wishlist []store.Wishlist) []FriendWishlist {
	res := make([]FriendWishlist, len(wishlist))
	for i, w := range wishlist {
		res[i] = mapStoreWishlistToFriendWishlist(w)
	}
	return res
}
