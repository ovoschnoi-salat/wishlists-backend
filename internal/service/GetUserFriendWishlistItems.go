package service

import (
	"backend/internal/middlewares"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type FriendWishlistItem struct {
	ID                       int64              `json:"id"`
	WishlistID               int64              `json:"wishlist_id"`
	Title                    string             `json:"title"`
	Description              string             `json:"description"`
	Price                    string             `json:"price"`
	Links                    []WishlistItemLink `json:"links"`
	Reservable               bool               `json:"reservable"`
	Reserved                 bool               `json:"reserved"`
	ReservationCanBeCanceled bool               `json:"reservation_can_be_canceled"`
}

// GetUserFriendWishlistItems godoc
// @Summary returns friends wishlist items
// @Tags Friends
// @Router /api/user/friend/wishlist/items [get]
// @Security ApiKeyAuth
// @Param wishlist_id query int true "Wishlist ID"
// @Produce json
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 200 {array} FriendWishlistItem
func (s *Service) GetUserFriendWishlistItems(c *gin.Context) {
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

	items, err := readAuthorizedList(c, s.db, func(q *store.Queries) (int64, error) {
		return q.CheckGuestWishlistAccess(c, store.CheckGuestWishlistAccessParams{ListID: wishlistID, ActorID: authData.User.ID})
	}, (*store.Queries).GetWishlistItems)
	if err != nil {
		sendAccessError(c, err, codes.NotFoundErrCode)
		return
	}

	c.JSON(http.StatusOK, mapStoreWishlistItemsToFriendWishlistItems(items, authData.User.ID))
}

func mapStoreWishlistItemsToFriendWishlistItems(items []store.WishlistItem, userID int64) []FriendWishlistItem {
	res := make([]FriendWishlistItem, len(items))
	for i, item := range items {
		res[i] = mapStoreWishlistItemToFriendWishlistItem(item, userID)
	}
	return res
}

func mapStoreWishlistItemToFriendWishlistItem(item store.WishlistItem, userID int64) FriendWishlistItem {
	// Parse links from JSON bytes
	var links []WishlistItemLink
	if len(item.Links) > 2 {
		json.Unmarshal(item.Links, &links)
	}

	return FriendWishlistItem{
		ID:                       item.ID,
		WishlistID:               item.WishlistID,
		Title:                    item.Title,
		Description:              item.Description,
		Price:                    item.Price,
		Links:                    links,
		Reservable:               item.Reservable,
		Reserved:                 item.ReservedBy.Valid,
		ReservationCanBeCanceled: item.ReservedBy.Valid && item.ReservedBy.Int64 == userID,
	}
}
