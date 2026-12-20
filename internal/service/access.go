package service

import (
	"context"
	"errors"
	"net/http"

	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func sendAccessError(c *gin.Context, err error, notFound codes.ErrorCode) {
	if errors.Is(err, pgx.ErrNoRows) {
		subcodeErrors.SendResponse(c, http.StatusNotFound, notFound, err)
		return
	}
	subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, err)
}

func sendChangeResult(c *gin.Context, changed bool, err error, notFound codes.ErrorCode) {
	switch {
	case err != nil:
		sendAccessError(c, err, notFound)
	case !changed:
		subcodeErrors.SendResponse(c, http.StatusConflict, codes.ConflictErrCode, nil)
	default:
		c.Status(http.StatusNoContent)
	}
}

// Lock both users in ID order before a write that depends on their relationship.
// Wishlist edits lock the owner through the same query. Access is read after
// acquiring the locks, so each operation sees the previous committed changes.
func (s *Service) withLockedUsers(ctx context.Context, actorID, otherID int64, run func(*store.Queries) error) error {
	return s.db.InTransaction(ctx, func(q *store.Queries) error {
		if err := q.LockUsers(ctx, store.LockUsersParams{ActorID: actorID, OtherID: otherID}); err != nil {
			return err
		}
		return run(q)
	})
}

func (s *Service) changeWishParticipation(ctx context.Context, actorID, wishID int64, run func(*store.Queries) (bool, error)) (bool, error) {
	ownerID, err := s.db.GetWishOwner(ctx, wishID)
	if err != nil {
		return false, err
	}
	var changed bool
	err = s.withLockedUsers(ctx, actorID, ownerID, func(q *store.Queries) error {
		var err error
		changed, err = run(q)
		return err
	})
	return changed, err
}

func readAuthorizedList[T any](
	ctx context.Context,
	db *store.Queries,
	checkAccess func(*store.Queries) (int64, error),
	readList func(*store.Queries, context.Context, int64) ([]T, error),
) ([]T, error) {
	var rows []T
	err := db.InReadTransaction(ctx, func(q *store.Queries) error {
		id, err := checkAccess(q)
		if err != nil {
			return err
		}
		rows, err = readList(q, ctx, id)
		return err
	})
	return rows, err
}

func replaceWishlistFriendAccess(ctx context.Context, q *store.Queries, wishlist store.Wishlist, users []int64) error {
	if !wishlist.IsPrivate || users == nil {
		users = []int64{}
	}
	return q.ReplaceWishlistFriendAccess(ctx, store.ReplaceWishlistFriendAccessParams{
		ListID: wishlist.ID, OwnerID: wishlist.OwnerID, UserIds: users,
	})
}

// acceptIncomingRequest also supports the implicit acceptance on a reverse send.
func acceptIncomingRequest(ctx context.Context, q *store.Queries, actorID, otherID int64) (bool, error) {
	if actorID == otherID {
		return false, nil
	}
	count, err := q.DenyFriendsRequest(ctx, store.DenyFriendsRequestParams{UserIDTo: actorID, UserIDFrom: otherID})
	if err != nil || count == 0 {
		return false, err
	}
	if _, err := q.DenyFriendsRequest(ctx, store.DenyFriendsRequestParams{UserIDTo: otherID, UserIDFrom: actorID}); err != nil {
		return false, err
	}
	if err := q.AddToFriends(ctx, store.AddToFriendsParams{UserID: actorID, FriendID: otherID}); err != nil {
		return false, err
	}
	err = q.ConvertLinkAccessForFriends(ctx, store.ConvertLinkAccessForFriendsParams{ActorID: actorID, OtherID: otherID})
	return err == nil, err
}
