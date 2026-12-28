-- name: GetUser :one
SELECT *
FROM users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT *
FROM users
WHERE username = $1;

-- name: CreateUser :one
INSERT INTO users (id, username, photo_url, displayed_name, language)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateUser :one
UPDATE users
SET updated_at = NOW(),
    username   = $2,
    photo_url  = $3
WHERE id = $1
RETURNING *;

-- name: UpdateUserSettings :execrows
UPDATE users
SET updated_at       = NOW(),
    displayed_name   = $2,
    open_to_requests = $3,
    language         = $4
WHERE id = $1;


-- name: GetSharedWishlistOwner :one
SELECT owner_id
FROM wishlists
WHERE share_uuid = $1;

-- name: GetSharedWishlist :one
SELECT *
FROM wishlists
WHERE share_uuid = $1 FOR KEY SHARE;

-- name: LockUsers :exec
SELECT id
FROM users
WHERE id = sqlc.arg(actor_id)::bigint
   OR id = sqlc.arg(other_id)::bigint
ORDER BY id
    FOR NO KEY UPDATE;

-- name: GetUserWishlists :many
SELECT *
FROM wishlists
WHERE owner_id = $1
ORDER BY id;

-- name: CreateWishlist :one
INSERT INTO wishlists (owner_id, title, description, is_private, split_request_privacy)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateWishlist :one
UPDATE wishlists
SET updated_at            = NOW(),
    title                 = $1,
    description           = $2,
    is_private            = $3,
    split_request_privacy = $4
WHERE id = $5
  AND owner_id = $6
RETURNING *;

-- name: RotateWishlistShareLink :one
UPDATE wishlists
SET share_uuid = gen_random_uuid()
WHERE id = sqlc.arg(list_id)
  AND owner_id = sqlc.arg(owner_id)
RETURNING share_uuid;

-- name: DeleteWishlist :execrows
DELETE
FROM wishlists
WHERE id = $1
  AND owner_id = $2;

-- name: CreateFriendsRequest :execrows
INSERT INTO friends_requests (user_id_from, user_id_to)
SELECT sqlc.arg(actor_id)::bigint, users.id
FROM users
WHERE users.id = sqlc.arg(other_id)::bigint
  AND users.open_to_requests
ON CONFLICT DO NOTHING;

-- name: GetIncomingFriendsRequests :many
SELECT *
FROM users
WHERE id IN (SELECT user_id_from FROM friends_requests WHERE user_id_to = $1);

-- name: GetOutcomingFriendsRequests :many
SELECT *
FROM users
WHERE id IN (SELECT user_id_to FROM friends_requests WHERE user_id_from = $1);

-- name: GetIncomingFriendsRequestsCount :one
SELECT COUNT(*)
FROM friends_requests
WHERE user_id_to = $1;

-- name: GetFriends :many
SELECT *
FROM users
WHERE id IN (SELECT friend_id FROM friends WHERE user_id = $1);

-- name: DenyFriendsRequest :execrows
DELETE
FROM friends_requests
WHERE user_id_to = $1
  AND user_id_from = $2;


-- name: CheckIfFriends :one
SELECT COUNT(*)
FROM friends
WHERE user_id = $1
  AND friend_id = $2;

-- name: AddToFriends :exec
INSERT INTO friends (user_id, friend_id)
VALUES ($1, $2),
       ($2, $1)
ON CONFLICT DO NOTHING;

-- name: HasFriendsRequest :one
SELECT EXISTS (SELECT 1
               FROM friends_requests
               WHERE user_id_from = sqlc.arg(actor_id)
                 AND user_id_to = sqlc.arg(other_id))
           AS present;

-- name: DeleteFriendship :execrows
DELETE
FROM friends
WHERE user_id = $1 AND friend_id = $2
   OR user_id = $2 AND friend_id = $1;


-- name: GetWishlistItems :many
SELECT *
FROM wishlist_items
WHERE wishlist_id = $1
ORDER BY id;

-- name: CheckWishlistOwnership :one
SELECT id
FROM wishlists
WHERE id = sqlc.arg(list_id)
  AND owner_id = sqlc.arg(actor_id);

-- name: CheckGuestWishlistAccess :one
SELECT w.id
FROM wishlists w
WHERE w.id = sqlc.arg(list_id)
  AND EXISTS (
      SELECT 1 FROM wishlist_guest_access a
      WHERE a.list_id = w.id AND a.user_id = sqlc.arg(actor_id)::bigint
  );

-- name: GetWish :one
SELECT *
FROM wishlist_items
WHERE id = $1
  AND owner_id = $2;

-- name: GetGuestWish :one
SELECT i.*
FROM wishlist_items i
WHERE i.id = sqlc.arg(wish_id)
  AND EXISTS (SELECT 1
              FROM wishlist_guest_access a
              WHERE a.list_id = i.wishlist_id
                AND a.user_id = sqlc.arg(actor_id)::bigint);

-- name: GetWishOwner :one
SELECT w.owner_id
FROM wishlists w
         JOIN wishlist_items i ON i.wishlist_id = w.id
WHERE i.id = $1;

-- name: CreateWish :one
INSERT INTO wishlist_items (wishlist_id, owner_id, title, description, price, links, reservable)
SELECT w.id,
       w.owner_id,
       sqlc.arg(title),
       sqlc.arg(description),
       sqlc.arg(price),
       sqlc.arg(links),
       sqlc.arg(reservable)
FROM wishlists w
WHERE w.id = sqlc.arg(wishlist_id)
  AND w.owner_id = sqlc.arg(owner_id)
    FOR KEY SHARE
RETURNING *;

-- name: UpdateWishlistItem :one
UPDATE wishlist_items
SET updated_at  = NOW(),
    title       = $1,
    description = $2,
    price       = $3,
    links       = $4,
    reservable  = sqlc.arg(reservable),
    reserved_by = CASE WHEN sqlc.arg(reservable) THEN reserved_by ELSE NULL END
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
RETURNING *;

-- name: ResetWishlistItemsReservationsForFriend :execrows
UPDATE wishlist_items
SET updated_at  = NOW(),
    reserved_by = NULL
WHERE owner_id = $1 AND reserved_by = $2
   OR reserved_by = $1 AND owner_id = $2;

-- name: ResetWishlistItemsSplitRequestsForFriend :execrows
DELETE
FROM wishlist_items_split_requests
WHERE (owner_id = $1 AND user_id = $2)
   OR (owner_id = $2 AND user_id = $1);

-- name: ReserveWishlistItem :one
WITH accessible AS MATERIALIZED (SELECT i.id
                                 FROM wishlist_items i
                                 WHERE i.id = sqlc.arg(wish_id)
                                   AND EXISTS (SELECT 1
                                               FROM wishlist_guest_access a
                                               WHERE a.list_id = i.wishlist_id
                                                 AND a.user_id = sqlc.arg(actor_id)::bigint)),
     reserved AS (
         UPDATE wishlist_items i
             SET reserved_by = sqlc.arg(actor_id), updated_at = NOW()
             WHERE i.id = (SELECT id FROM accessible) AND i.reservable AND i.reserved_by IS NULL
             RETURNING i.id)
SELECT EXISTS (SELECT 1 FROM reserved) AS changed
FROM accessible;

-- name: CancelWishlistItemReservation :execrows
UPDATE wishlist_items
SET updated_at  = NOW(),
    reserved_by = NULL
WHERE id = $1
  AND reserved_by = $2;

-- name: DeleteWish :execrows
DELETE
FROM wishlist_items
WHERE id = $1
  AND owner_id = $2;

-- name: CheckFriendWishlistCollectionAccess :one
SELECT user_id
FROM friends
WHERE user_id = sqlc.arg(owner_id)
  AND friend_id = sqlc.arg(actor_id);

-- name: GetFriendWishlists :many
SELECT w.*
FROM wishlists w
WHERE w.owner_id = sqlc.arg(owner_id)
  AND EXISTS (
      SELECT 1 FROM wishlist_guest_access a
      WHERE a.list_id = w.id AND a.user_id = sqlc.arg(actor_id)::bigint
  )
ORDER BY w.id;

-- name: GetWishlistAccessList :many
SELECT sqlc.embed(u), a.is_link_access
FROM (
    SELECT f.user_id, false AS is_link_access
    FROM wishlist_access_list f
    WHERE f.list_id = sqlc.arg(list_id)
    UNION ALL
    SELECT l.user_id, true AS is_link_access
    FROM wishlist_link_access l
    WHERE l.list_id = sqlc.arg(list_id)
) a
JOIN users u ON u.id = a.user_id
ORDER BY u.id;

-- name: GrantSharedWishlistAccess :exec
WITH eligible AS (
    SELECT w.id, w.owner_id, w.is_private, f.user_id IS NOT NULL AS is_friend
    FROM wishlists w
    LEFT JOIN friends f ON f.user_id = w.owner_id AND f.friend_id = sqlc.arg(actor_id)::bigint
    WHERE w.id = sqlc.arg(list_id)
      AND w.share_uuid = sqlc.arg(share_uuid)
      AND w.owner_id <> sqlc.arg(actor_id)
), friend_grant AS (
    INSERT INTO wishlist_access_list (list_id, owner_id, user_id)
    SELECT id, owner_id, sqlc.arg(actor_id)
    FROM eligible
    WHERE is_friend AND is_private
    ON CONFLICT DO NOTHING
)
INSERT INTO wishlist_link_access (list_id, user_id)
SELECT id, sqlc.arg(actor_id)
FROM eligible
WHERE NOT is_friend
ON CONFLICT DO NOTHING;

-- name: DeleteUserFromAccessLists :exec
WITH removed_friend_access AS (
    DELETE FROM wishlist_access_list
    WHERE (owner_id = sqlc.arg(actor_id) AND user_id = sqlc.arg(other_id))
       OR (owner_id = sqlc.arg(other_id) AND user_id = sqlc.arg(actor_id))
)
DELETE FROM wishlist_link_access a
USING wishlists w
WHERE a.list_id = w.id
  AND ((w.owner_id = sqlc.arg(actor_id) AND a.user_id = sqlc.arg(other_id))
    OR (w.owner_id = sqlc.arg(other_id) AND a.user_id = sqlc.arg(actor_id)));

-- name: ConvertLinkAccessForFriends :exec
WITH removed AS (
    DELETE FROM wishlist_link_access a
    USING wishlists w
    WHERE a.list_id = w.id
      AND ((w.owner_id = sqlc.arg(actor_id) AND a.user_id = sqlc.arg(other_id))
        OR (w.owner_id = sqlc.arg(other_id) AND a.user_id = sqlc.arg(actor_id)))
    RETURNING a.list_id, a.user_id
)
INSERT INTO wishlist_access_list (list_id, owner_id, user_id)
SELECT r.list_id, w.owner_id, r.user_id
FROM removed r
JOIN wishlists w ON w.id = r.list_id
WHERE w.is_private
ON CONFLICT DO NOTHING;

-- name: ReplaceWishlistFriendAccess :exec
WITH removed AS (
    DELETE FROM wishlist_access_list a
        WHERE a.list_id = sqlc.arg(list_id)
            AND NOT (a.user_id = ANY (sqlc.arg(user_ids)::bigint[])))
INSERT
INTO wishlist_access_list (list_id, owner_id, user_id)
SELECT sqlc.arg(list_id), f.user_id, f.friend_id
FROM friends f
WHERE f.user_id = sqlc.arg(owner_id)
  AND f.friend_id = ANY (sqlc.arg(user_ids)::bigint[])
ON CONFLICT DO NOTHING;

-- name: RevokeWishlistLinkAccess :one
WITH revoked AS (
    DELETE FROM wishlist_link_access a
    USING wishlists w
    WHERE a.list_id = w.id
      AND w.id = sqlc.arg(list_id)
      AND w.owner_id = sqlc.arg(owner_id)
      AND CASE
          WHEN sqlc.narg(target_user_id)::bigint IS NOT NULL THEN a.user_id = sqlc.narg(target_user_id)::bigint
          ELSE NOT (a.user_id = ANY (sqlc.arg(keep_user_ids)::bigint[]))
      END
    RETURNING a.list_id, a.user_id
),
cleared_reservations AS (
    UPDATE wishlist_items i
    SET reserved_by = NULL
    FROM revoked r
    WHERE i.wishlist_id = r.list_id AND i.reserved_by = r.user_id
),
deleted_split_requests AS (
    DELETE FROM wishlist_items_split_requests s
    USING revoked r
    WHERE s.list_id = r.list_id AND s.user_id = r.user_id
)
SELECT count(*) FROM revoked;

-- name: CheckWishSplitRequestsAccess :one
SELECT i.id
FROM wishlist_items i
JOIN wishlists w ON w.id = i.wishlist_id
WHERE i.id = sqlc.arg(wish_id)
  AND ((w.owner_id = sqlc.arg(actor_id)::bigint AND w.split_request_privacy = 'visible_to_owner')
    OR EXISTS (SELECT 1 FROM wishlist_guest_access a WHERE a.list_id = w.id AND a.user_id = sqlc.arg(actor_id)));

-- name: GetWishSplitRequests :many
SELECT u.*
FROM wishlist_items_split_requests r
JOIN users u ON u.id = r.user_id
WHERE r.wish_id = $1
ORDER BY u.id;

-- name: CreateWishSplitRequest :one
WITH accessible AS MATERIALIZED (SELECT i.id, w.id AS list_id, w.owner_id
                                 FROM wishlist_items i
                                          JOIN wishlists w ON w.id = i.wishlist_id
                                 WHERE i.id = sqlc.arg(wish_id)
                                   AND (w.owner_id = sqlc.arg(actor_id)::bigint
                                     OR EXISTS (SELECT 1
                                                FROM wishlist_guest_access a
                                                WHERE a.list_id = w.id
                                                  AND a.user_id = sqlc.arg(actor_id)))
                                     FOR KEY SHARE OF i, w),
     created AS (
         INSERT INTO wishlist_items_split_requests (list_id, owner_id, wish_id, user_id)
             SELECT list_id, owner_id, id, sqlc.arg(actor_id) FROM accessible
             ON CONFLICT DO NOTHING
             RETURNING wish_id)
SELECT EXISTS (SELECT 1 FROM created) AS changed
FROM accessible;

-- name: DeleteWishSplitRequest :execrows
DELETE
FROM wishlist_items_split_requests
WHERE wish_id = $1
  AND user_id = $2;