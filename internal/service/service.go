package service

import (
	"backend/internal/notifications"
	"backend/internal/store"

	"github.com/gin-gonic/gin"
)

type Service struct {
	db             *store.Queries
	friendNotifier *notifications.FriendRequestNotifier
}

func NewService(db *store.Queries, friendNotifier *notifications.FriendRequestNotifier) *Service {
	return &Service{
		db:             db,
		friendNotifier: friendNotifier,
	}
}

func (s *Service) RegisterHandlers(g *gin.RouterGroup) {
	g = g.Group("/api")

	g.GET("/user/settings", s.GetUserSettings)
	g.PATCH("/user/settings", s.UpdateUserSettings)

	g.GET("/user/wishlists", s.GetUserWishlists)
	g.POST("/user/wishlist", s.CreateWishlist)
	g.PATCH("/user/wishlist", s.UpdateUserWishlist)
	g.DELETE("/user/wishlist", s.DeleteWishlist)

	g.GET("/user/wishlist/items", s.GetUserWishlistItems)
	g.GET("/user/wishlist/access", s.GetUserWishlistAccessList)
	g.DELETE("/user/wishlist/access/link", s.DeleteUserWishlistLinkAccess)
	g.POST("/user/wishlist/share/rotate", s.RotateUserWishlistShareLink)
	g.POST("/user/wishlist/item", s.CreateUserWishlistItem)
	g.PATCH("/user/wishlist/item", s.UpdateUserWishlistItem)
	g.DELETE("/user/wish", s.DeleteUserWish)
	g.GET("/user/wishlist/item", s.GetUserWishlistItem)

	g.GET("/user/friends/requests/outcoming", s.GetUserOutcomingFriendsRequests)
	g.GET("/user/friends/requests/incoming", s.GetUserIncomingFriendsRequests)
	g.GET("/user/friends/requests/incoming/count", s.GetUserIncomingFriendsRequestsCount)
	g.POST("/user/friend/request", s.CreateUserFriendsRequest)
	g.POST("/user/friend/request/accept", s.AcceptUserIncomingFriendsRequest)
	g.POST("/user/friend/request/deny", s.DenyUserIncomingFriendsRequest)

	g.GET("/user/friends", s.GetFriends)
	g.DELETE("/user/friend", s.DeleteFriend)
	g.GET("/user/friend/wishlists", s.GetUserFriendWishlists)
	g.GET("/user/friend/wishlist/items", s.GetUserFriendWishlistItems)
	g.GET("/user/friend/wishlist/item", s.GetUserFriendWishlistItem)
	g.POST("/user/friend/wishlist/wish/reservation/reserve", s.ReserveFriendWish)
	g.POST("/user/friend/wishlist/wish/reservation/cancel", s.CancelFriendWishReservation)

	g.GET("/user/wishlist/item/split-requests", s.GetWishSplitRequests)
	g.POST("/user/friend/wishlist/wish/split-request", s.CreateWishSplitRequest)
	g.DELETE("/user/friend/wishlist/wish/split-request", s.DeleteWishSplitRequest)

	g.GET("/shared/wishlist", s.GetSharedWishlist)
}
