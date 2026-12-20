-- +goose Up
CREATE TABLE wishlist_link_access (
    list_id    BIGINT    NOT NULL REFERENCES wishlists (id) ON DELETE CASCADE,
    user_id    BIGINT    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    PRIMARY KEY (list_id, user_id)
);
CREATE INDEX wishlist_link_access_user_id_list_id_idx ON wishlist_link_access (user_id, list_id);

CREATE VIEW wishlist_guest_access AS
SELECT w.id AS list_id, f.friend_id AS user_id
FROM wishlists w
JOIN friends f ON f.user_id = w.owner_id
WHERE f.friend_id <> w.owner_id
  AND (NOT w.is_private OR EXISTS (
      SELECT 1 FROM wishlist_access_list a
      WHERE a.list_id = w.id AND a.user_id = f.friend_id
  ))
UNION ALL
SELECT w.id, a.user_id
FROM wishlists w
JOIN wishlist_link_access a ON a.list_id = w.id
WHERE a.user_id <> w.owner_id;

-- +goose Down
DROP VIEW wishlist_guest_access;
DROP TABLE wishlist_link_access;
