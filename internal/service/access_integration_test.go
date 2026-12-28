//go:build integration

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"backend/internal/config"
	"backend/internal/middlewares"
	requestuuid "backend/internal/middlewares/uuid"
	"backend/internal/notifications"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const (
	ownerItems  = "/api/user/wishlist/items?wishlist_id="
	guestItems  = "/api/user/friend/wishlist/items?wishlist_id="
	guestItem   = "/api/user/friend/wishlist/item?wish_id="
	ownerItem   = "/api/user/wishlist/item?item_id="
	accessList  = "/api/user/wishlist/access?wishlist_id="
	wishlist    = "/api/user/wishlist?wishlist_id="
	reserve     = "/api/user/friend/wishlist/wish/reservation/reserve?wish_id="
	cancel      = "/api/user/friend/wishlist/wish/reservation/cancel?wish_id="
	split       = "/api/user/friend/wishlist/wish/split-request?wish_id="
	showSplit   = "/api/user/wishlist/item/split-requests?item_id="
	sendFriend  = "/api/user/friend/request?username="
	accept      = "/api/user/friend/request/accept?friend_id="
	friend      = "/api/user/friend?friend_id="
	friendLists = "/api/user/friend/wishlists?friend_id="
)

type accessFixture struct {
	pool   *pgxpool.Pool
	router *gin.Engine
}

func newAccessFixture(t *testing.T) accessFixture {
	t.Helper()
	return newAccessFixtureWithNotifier(t, nil)
}

func newAccessFixtureWithNotifier(t *testing.T, notifier *notifications.FriendRequestNotifier) accessFixture {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("cannot configure test database")
	}
	t.Cleanup(admin.Close)
	schema := "access_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("cannot configure test database")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("cannot create test database pool")
	}
	t.Cleanup(pool.Close)
	gin.SetMode(gin.TestMode)
	f := accessFixture{pool: pool, router: gin.New()}

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(db, "../../migrations", 3); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO users (id, username, displayed_name, photo_url, language)
		SELECT id, 'user' || id, 'Test', '', 'en' FROM generate_series(1, 5) AS id;
		INSERT INTO friends (user_id, friend_id) VALUES (1, 2), (2, 1);
		INSERT INTO wishlists (owner_id, title, description, is_private)
		VALUES (1, 'private', '', true), (1, 'open', '', false), (2, 'friend', '', true),
		       (3, 'guest', '', true), (1, 'unshared', '', true);
		INSERT INTO wishlist_access_list (list_id, owner_id, user_id) VALUES (1, 1, 2), (3, 2, 1);
		INSERT INTO wishlist_items (owner_id, wishlist_id, title, description, price, links, reservable)
		VALUES (1, 1, 'private wish', '', '0', '[{"title":"gift","url":"https://example.com"}]', true),
		       (1, 2, 'open wish', '', '0', '[]', true),
		       (2, 3, 'friend wish', '', '0', '[]', true),
		       (1, 1, 'unreservable wish', '', '0', '[]', false);`)
	if err := goose.Up(db, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	q := store.New(pool)
	f.router.Use(requestuuid.Generator)
	NewService(q, notifier).RegisterHandlers(f.router.Group("", middlewares.NewTgAuthMiddleware("", q, config.DEV)))
	return f
}

func (f accessFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f accessFixture) count(t *testing.T, sql string, want int) {
	t.Helper()
	var got int
	if err := f.pool.QueryRow(context.Background(), sql).Scan(&got); err != nil || got != want {
		t.Fatalf("query %q returned %d, want %d (error %v)", sql, got, want, err)
	}
}

func (f accessFixture) request(actor int, method, path, body string) *httptest.ResponseRecorder {
	return f.requestAs(actor, fmt.Sprintf("user%d", actor), method, path, body)
}

func (f accessFixture) requestAs(actor int, username, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	user := fmt.Sprintf(`{"id":%d,"username":%q,"first_name":"Test"}`, actor, username)
	req.Header.Set("Authorization", "tma "+url.Values{"user": {user}}.Encode())
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f accessFixture) check(t *testing.T, actor int, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	rec := f.request(actor, method, path, body)
	if rec.Code != status {
		t.Fatalf("actor %d %s %s got %d, want %d, body %s", actor, method, strings.Split(path, "?")[0], rec.Code, status, rec.Body)
	}
	return rec
}

func (f accessFixture) shared(t *testing.T, actor, listID int) {
	t.Helper()
	var link uuid.UUID
	if err := f.pool.QueryRow(context.Background(), "SELECT share_uuid FROM wishlists WHERE id = $1", listID).Scan(&link); err != nil {
		t.Fatal("read test share link:", err)
	}
	rec := f.check(t, actor, "GET", "/api/shared/wishlist?wishlist_uuid="+link.String(), "", http.StatusOK)
	if strings.Contains(rec.Body.String(), "share_uuid") {
		t.Fatal("shared response exposed the share UUID")
	}
}

func expectResponseCode(t *testing.T, rec *httptest.ResponseRecorder, code codes.ErrorCode) {
	t.Helper()
	var response subcodeErrors.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Subcode != code || response.RequestUUID == uuid.Nil {
		t.Fatalf("unexpected error response: %+v", response)
	}
}

func wishlistEdit(private bool, aclFields string) string {
	return fmt.Sprintf(`{"title":"updated","description":"","is_private":%t,"split_request_privacy":"invisible_to_owner"%s}`, private, aclFields)
}

func wishEdit(reservable bool) string {
	return fmt.Sprintf(`{"title":"updated","description":"","price":"0","links":[],"reservable":%t}`, reservable)
}

func TestWishlistAccess(t *testing.T) {
	f := newAccessFixture(t)
	f.count(t, "SELECT count(*) FROM wishlist_access_list", 2)
	owner := f.check(t, 1, "GET", ownerItems+"1", "", 200)
	if strings.Contains(owner.Body.String(), `"reserved"`) || !strings.Contains(owner.Body.String(), "https://example.com") {
		t.Fatalf("unexpected owner view: %s", owner.Body)
	}
	if empty := f.check(t, 1, "GET", ownerItems+"5", "", 200).Body.String(); empty != "[]" {
		t.Fatalf("expected an empty item list, got %s", empty)
	}
	f.check(t, 2, "GET", friendLists+"1", "", 200)
	f.check(t, 2, "GET", guestItems+"2", "", 200)
	f.check(t, 2, "GET", guestItems+"1", "", 200)
	for _, id := range []string{"5", "999"} {
		expectResponseCode(t, f.check(t, 2, "GET", guestItems+id, "", 404), codes.NotFoundErrCode)
	}
	f.check(t, 1, "GET", guestItems+"1", "", 404)
	f.check(t, 3, "GET", friendLists+"1", "", 404)
	for _, id := range []string{"1", "999"} {
		expectResponseCode(t, f.check(t, 3, "GET", guestItem+id, "", 404), codes.WishNotFoundErrCode)
		expectResponseCode(t, f.check(t, 3, "POST", reserve+id, "", 404), codes.WishNotFoundErrCode)
	}
	f.shared(t, 3, 1)
	f.shared(t, 3, 1)
	f.shared(t, 3, 2)
	f.count(t, "SELECT count(*) FROM wishlist_link_access WHERE user_id = 3", 2)
	f.count(t, "SELECT count(*) FROM friends WHERE user_id = 3 OR friend_id = 3", 0)
	f.check(t, 3, "GET", friendLists+"1", "", 404)
	f.check(t, 3, "GET", guestItems+"2", "", 200)
	f.check(t, 3, "GET", guestItems+"1", "", 200)
	f.check(t, 3, "GET", guestItem+"1", "", 200)
	f.check(t, 3, "DELETE", wishlist+"1", "", 404)
	f.check(t, 3, "PATCH", ownerItem+"1", wishEdit(false), 404)
	f.check(t, 3, "POST", reserve+"1", "", 204)
	if got := f.check(t, 3, "GET", showSplit+"1", "", 200).Body.String(); got != `{"split_requests":[],"request_from_user_exists":false}` {
		t.Fatalf("expected no split requests, got %s", got)
	}
	f.check(t, 3, "POST", split+"1", "", 204)
	expectResponseCode(t, f.check(t, 3, "POST", split+"1", "", 409), codes.ConflictErrCode)
	f.check(t, 3, "GET", showSplit+"1", "", 200)

	for _, tt := range []struct {
		wishlistID string
		want       string
	}{
		{"1", `{"users_with_access":[{"id":2,"username":"user2","name":"Test","photo_url":""}],"users_with_link_access":[{"id":3,"username":"user3","name":"Test","photo_url":""}]}`},
		{"2", `{"users_with_access":[],"users_with_link_access":[{"id":3,"username":"user3","name":"Test","photo_url":""}]}`},
		{"5", `{"users_with_access":[],"users_with_link_access":[]}`},
	} {
		if got := f.check(t, 1, "GET", accessList+tt.wishlistID, "", 200).Body.String(); got != tt.want {
			t.Errorf("wishlist %s access list = %s, want %s", tt.wishlistID, got, tt.want)
		}
	}
	for _, id := range []string{"1", "999"} {
		expectResponseCode(t, f.check(t, 3, "GET", accessList+id, "", 404), codes.NotFoundErrCode)
	}
	f.shared(t, 4, 1)
	f.check(t, 4, "POST", split+"1", "", 204)
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(true, `,"users_with_link_access":[4]`), 200)
	f.check(t, 2, "GET", guestItems+"1", "", 200)
	f.check(t, 3, "GET", guestItems+"1", "", 404)
	f.check(t, 3, "GET", showSplit+"1", "", 404)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE id = 1 AND reserved_by IS NULL", 1)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE wish_id = 1 AND user_id = 3", 0)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE wish_id = 1 AND user_id = 4", 1)
	f.check(t, 4, "GET", guestItems+"1", "", 200)
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(true, `,"users_with_link_access":[]`), 200)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE wish_id = 1", 0)
	f.shared(t, 3, 1)
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(true, `,"users_with_access":[]`), 200)
	f.check(t, 2, "GET", guestItems+"1", "", 404)
	f.check(t, 3, "GET", guestItems+"1", "", 200)
	f.shared(t, 2, 1)
	f.check(t, 2, "GET", guestItems+"1", "", 200)
	f.count(t, "SELECT count(*) FROM wishlist_access_list WHERE list_id = 1 AND user_id = 2", 1)

	// A user can have both grounds of access. Revoking either row preserves the other.
	f.exec(t, "INSERT INTO wishlist_link_access (list_id, user_id) VALUES (1, 2)")
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(true, `,"users_with_access":[]`), 200)
	f.check(t, 2, "GET", guestItems+"1", "", 200)
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(true, `,"users_with_access":[2]`), 200)
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(true, `,"users_with_link_access":[3]`), 200)
	f.check(t, 2, "GET", guestItems+"1", "", 200)
	f.count(t, "SELECT count(*) FROM wishlist_link_access WHERE list_id = 1 AND user_id = 2", 0)

	f.shared(t, 3, 5)
	if got := f.check(t, 3, "GET", guestItems+"5", "", 200).Body.String(); got != "[]" {
		t.Fatalf("expected no guest items, got %s", got)
	}
}

func TestDeleteUserWishlistLinkAccess(t *testing.T) {
	f := newAccessFixture(t)
	const revoke = "/api/user/wishlist/access/link?wishlist_id="
	f.shared(t, 3, 1)
	f.shared(t, 3, 2)
	f.shared(t, 4, 1)
	f.check(t, 3, "POST", reserve+"1", "", 204)
	f.check(t, 3, "POST", reserve+"2", "", 204)
	f.check(t, 3, "POST", split+"1", "", 204)
	f.check(t, 3, "POST", split+"2", "", 204)
	f.check(t, 4, "POST", split+"1", "", 204)

	for _, query := range []string{"invalid&user_id=3", "1", "1&user_id=invalid"} {
		expectResponseCode(t, f.check(t, 1, "DELETE", revoke+query, "", 400), codes.InvalidRequestParametersErrCode)
	}
	expectResponseCode(t, f.check(t, 3, "DELETE", revoke+"1&user_id=3", "", 404), codes.NotFoundErrCode)
	expectResponseCode(t, f.check(t, 1, "DELETE", revoke+"999&user_id=3", "", 404), codes.NotFoundErrCode)
	f.check(t, 3, "GET", guestItems+"1", "", 200)

	f.check(t, 1, "DELETE", revoke+"1&user_id=3", "", 204)
	expectResponseCode(t, f.check(t, 1, "DELETE", revoke+"1&user_id=3", "", 404), codes.NotFoundErrCode)
	f.check(t, 3, "GET", guestItems+"1", "", 404)
	f.check(t, 3, "GET", guestItems+"2", "", 200)
	f.check(t, 4, "GET", guestItems+"1", "", 200)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE id = 1 AND reserved_by IS NULL", 1)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE id = 2 AND reserved_by = 3", 1)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE user_id = 3 AND list_id = 1", 0)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE user_id = 3 AND list_id = 2", 1)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE user_id = 4 AND list_id = 1", 1)
	f.shared(t, 3, 1)
	f.check(t, 3, "GET", guestItems+"1", "", 200)

	f.exec(t, "INSERT INTO wishlist_link_access (list_id, user_id) VALUES (1, 2)")
	f.check(t, 2, "POST", reserve+"1", "", 204)
	f.check(t, 2, "POST", split+"1", "", 204)
	f.check(t, 1, "DELETE", revoke+"1&user_id=2", "", 204)
	f.check(t, 2, "GET", guestItems+"1", "", 200)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE id = 1 AND reserved_by IS NULL", 1)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE user_id = 2 AND list_id = 1", 0)

	f.check(t, 1, "DELETE", revoke+"2&user_id=3", "", 204)
	f.check(t, 3, "GET", guestItems+"2", "", 404)
}

func TestRotateUserWishlistShareLink(t *testing.T) {
	f := newAccessFixture(t)
	const rotate = "/api/user/wishlist/share/rotate?wishlist_id="
	const open = "/api/shared/wishlist?wishlist_uuid="

	var original uuid.UUID
	if err := f.pool.QueryRow(context.Background(), "SELECT share_uuid FROM wishlists WHERE id = 1").Scan(&original); err != nil {
		t.Fatal("read original share UUID:", err)
	}
	f.check(t, 3, http.MethodGet, open+original.String(), "", http.StatusOK)
	f.check(t, 4, http.MethodGet, guestItems+"1", "", http.StatusNotFound)

	for _, invalidID := range []string{"", "invalid"} {
		expectResponseCode(t, f.check(t, 1, http.MethodPost, rotate+invalidID, "", http.StatusBadRequest), codes.InvalidRequestParametersErrCode)
	}
	expectResponseCode(t, f.check(t, 3, http.MethodPost, rotate+"1", "", http.StatusNotFound), codes.NotFoundErrCode)
	expectResponseCode(t, f.check(t, 1, http.MethodPost, rotate+"999", "", http.StatusNotFound), codes.NotFoundErrCode)
	f.check(t, 3, http.MethodGet, open+original.String(), "", http.StatusOK)

	rotateAsOwner := func(previous uuid.UUID) uuid.UUID {
		t.Helper()
		rec := f.check(t, 1, http.MethodPost, rotate+"1", "", http.StatusOK)
		var response struct {
			ShareUUID uuid.UUID `json:"share_uuid"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.ShareUUID == uuid.Nil || response.ShareUUID == previous {
			t.Fatal("rotation did not return a new share UUID")
		}
		expectResponseCode(t, f.check(t, 4, http.MethodGet, open+previous.String(), "", http.StatusNotFound), codes.NotFoundErrCode)
		return response.ShareUUID
	}

	first := rotateAsOwner(original)
	f.check(t, 3, http.MethodGet, guestItems+"1", "", http.StatusOK)
	f.check(t, 2, http.MethodGet, guestItems+"1", "", http.StatusOK)
	f.check(t, 4, http.MethodGet, guestItems+"1", "", http.StatusNotFound)
	f.check(t, 3, http.MethodGet, open+first.String(), "", http.StatusOK)

	second := rotateAsOwner(first)
	f.check(t, 4, http.MethodGet, open+second.String(), "", http.StatusOK)
	f.check(t, 4, http.MethodGet, guestItems+"1", "", http.StatusOK)
}

func TestWishlistItemsReadSharesAccessSnapshot(t *testing.T) {
	f := newAccessFixture(t)
	f.shared(t, 3, 1)
	q := store.New(f.pool)

	items, err := readAuthorizedList(t.Context(), q, func(tx *store.Queries) (int64, error) {
		return tx.CheckGuestWishlistAccess(t.Context(), store.CheckGuestWishlistAccessParams{ListID: 1, ActorID: 3})
	}, func(tx *store.Queries, ctx context.Context, listID int64) ([]store.WishlistItem, error) {
		f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(true, `,"users_with_link_access":[]`), 200)
		f.exec(t, `INSERT INTO wishlist_items (owner_id, wishlist_id, title, description, price, links, reservable)
			VALUES (1, 1, 'added after revocation', '', '0', '[]', true)`)
		return tx.GetWishlistItems(ctx, listID)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != 1 || items[1].ID != 4 {
		t.Fatalf("expected original wishlist items, got %+v", items)
	}
	expectResponseCode(t, f.check(t, 3, "GET", guestItems+"1", "", 404), codes.NotFoundErrCode)
}

func TestFriendTransitions(t *testing.T) {
	f := newAccessFixture(t)
	f.shared(t, 3, 1)
	f.shared(t, 3, 2)
	f.shared(t, 1, 4)
	f.check(t, 1, "POST", sendFriend+"3", "", 204)
	f.check(t, 1, "POST", accept+"3", "", 404)
	f.exec(t, "UPDATE users SET open_to_requests = false WHERE id = 1")
	f.check(t, 4, "POST", sendFriend+"1", "", 404)
	f.check(t, 3, "POST", sendFriend+"1", "", 204)
	f.check(t, 3, "POST", sendFriend+"1", "", 204)
	f.count(t, "SELECT count(*) FROM friends WHERE (user_id, friend_id) IN ((1, 3), (3, 1))", 2)
	f.count(t, "SELECT count(*) FROM wishlist_link_access", 0)
	f.count(t, "SELECT count(*) FROM wishlist_access_list WHERE (list_id, user_id) IN ((1, 3), (4, 1))", 2)
	if got := f.check(t, 1, "GET", accessList+"1", "", 200).Body.String(); got != `{"users_with_access":[{"id":2,"username":"user2","name":"Test","photo_url":""},{"id":3,"username":"user3","name":"Test","photo_url":""}],"users_with_link_access":[]}` {
		t.Fatalf("wishlist access list after accepting friendship: %s", got)
	}
	f.count(t, "SELECT count(*) FROM wishlist_access_list WHERE list_id = 2", 0)
	f.check(t, 4, "POST", sendFriend+"5", "", 204)
	f.check(t, 5, "POST", accept+"4", "", 204)
	f.check(t, 5, "POST", accept+"4", "", 404)
	f.check(t, 5, "DELETE", friend+"4", "", 204)

	start := make(chan struct{})
	results := make(chan int, 2)
	for _, pair := range [][2]int{{4, 5}, {5, 4}} {
		go func() {
			<-start
			results <- f.request(pair[0], "POST", sendFriend+fmt.Sprint(pair[1]), "").Code
		}()
	}
	close(start)
	for range 2 {
		if got := <-results; got != 204 {
			t.Fatalf("parallel send returned %d", got)
		}
	}
	f.count(t, "SELECT count(*) FROM friends WHERE (user_id, friend_id) IN ((4, 5), (5, 4))", 2)
	f.count(t, "SELECT count(*) FROM friends_requests", 0)
	if got := f.check(t, 4, "GET", friendLists+"5", "", 200).Body.String(); got != "[]" {
		t.Fatalf("expected no friend wishlists, got %s", got)
	}
}

func TestGiftParticipation(t *testing.T) {
	f := newAccessFixture(t)
	f.shared(t, 3, 1)
	f.shared(t, 2, 4)
	f.exec(t, "INSERT INTO wishlist_link_access (list_id, user_id) VALUES (1, 2), (2, 2), (3, 1)")
	f.check(t, 2, "POST", reserve+"4", "", 409)
	f.check(t, 1, "POST", reserve+"1", "", 404)

	start := make(chan struct{})
	results := make(chan int, 2)
	for _, actor := range []int{2, 3} {
		go func() {
			<-start
			results <- f.request(actor, "POST", reserve+"1", "").Code
		}()
	}
	close(start)
	first, second := <-results, <-results
	if !(first == 204 && second == 409 || first == 409 && second == 204) {
		t.Fatalf("parallel reservations returned %d and %d", first, second)
	}
	f.check(t, 1, "PATCH", ownerItem+"1", wishEdit(false), 200)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE id = 1 AND reserved_by IS NULL AND NOT reservable", 1)
	f.check(t, 2, "POST", reserve+"1", "", 409)
	f.check(t, 1, "PATCH", ownerItem+"1", wishEdit(true), 200)
	f.check(t, 2, "POST", reserve+"1", "", 204)
	f.check(t, 1, "POST", reserve+"3", "", 204)
	f.check(t, 2, "POST", split+"1", "", 204)
	f.check(t, 1, "POST", split+"3", "", 204)
	f.check(t, 1, "POST", split+"1", "", 204)
	f.check(t, 1, "GET", showSplit+"1", "", 404)
	f.exec(t, "UPDATE wishlists SET split_request_privacy = 'visible_to_owner' WHERE id = 1")
	if got := f.check(t, 1, "GET", showSplit+"1", "", 200).Body.String(); !strings.Contains(got, `"request_from_user_exists":true`) {
		t.Fatalf("split request response: %s", got)
	}
	f.exec(t, `CREATE FUNCTION refuse_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'test cleanup failure'; END; $$;
		CREATE TRIGGER refuse_cleanup BEFORE DELETE ON wishlist_link_access
		FOR EACH ROW EXECUTE FUNCTION refuse_cleanup();`)
	f.check(t, 1, "DELETE", friend+"2", "", 500)
	f.count(t, "SELECT count(*) FROM friends", 2)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE reserved_by IS NOT NULL", 2)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests", 3)
	f.count(t, "SELECT count(*) FROM wishlist_access_list", 2)
	f.count(t, "SELECT count(*) FROM wishlist_link_access", 5)
	f.exec(t, "DROP TRIGGER refuse_cleanup ON wishlist_link_access")
	f.check(t, 1, "DELETE", friend+"2", "", 204)
	f.count(t, "SELECT count(*) FROM friends", 0)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE reserved_by IS NOT NULL", 0)
	f.count(t, "SELECT count(*) FROM wishlist_access_list", 0)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE wish_id = 1 AND user_id = 1", 1)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests", 1)
	f.count(t, "SELECT count(*) FROM wishlist_link_access", 2)
	f.check(t, 2, "GET", guestItems+"1", "", 404)
	f.check(t, 2, "GET", guestItems+"2", "", 404)
	f.check(t, 1, "GET", guestItems+"3", "", 404)
	f.check(t, 3, "GET", guestItems+"1", "", 200)
	f.check(t, 2, "GET", guestItems+"4", "", 200)
	f.shared(t, 2, 1)
	f.check(t, 2, "GET", guestItems+"1", "", 200)
}

func TestWishlistAccessRollback(t *testing.T) {
	f := newAccessFixture(t)
	f.exec(t, `CREATE FUNCTION refuse_acl_change() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'test ACL failure'; END; $$;
		CREATE TRIGGER refuse_acl_change BEFORE DELETE ON wishlist_access_list
		FOR EACH ROW EXECUTE FUNCTION refuse_acl_change();`)
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(false, ""), 500)
	f.count(t, "SELECT count(*) FROM wishlists WHERE id = 1 AND is_private AND title = 'private'", 1)
	f.count(t, "SELECT count(*) FROM wishlist_access_list WHERE list_id = 1 AND user_id = 2", 1)

	f.shared(t, 3, 1)
	f.exec(t, `DROP TRIGGER refuse_acl_change ON wishlist_access_list;
		CREATE TRIGGER refuse_split_cleanup BEFORE DELETE ON wishlist_items_split_requests
		FOR EACH ROW EXECUTE FUNCTION refuse_acl_change();`)
	f.check(t, 3, "POST", reserve+"1", "", 204)
	f.check(t, 3, "POST", split+"1", "", 204)
	f.check(t, 1, "PATCH", wishlist+"1", wishlistEdit(false, `,"users_with_link_access":[]`), 500)
	f.check(t, 1, "DELETE", "/api/user/wishlist/access/link?wishlist_id=1&user_id=3", "", 500)
	f.count(t, "SELECT count(*) FROM wishlist_items WHERE id = 1 AND reserved_by = 3", 1)
	f.count(t, "SELECT count(*) FROM wishlist_items_split_requests WHERE user_id = 3 AND list_id = 1", 1)
	f.count(t, "SELECT count(*) FROM wishlists WHERE id = 1 AND is_private AND title = 'private'", 1)
	f.count(t, "SELECT count(*) FROM wishlist_access_list WHERE list_id = 1 AND user_id = 2", 1)
	f.count(t, "SELECT count(*) FROM wishlist_link_access WHERE list_id = 1 AND user_id = 3", 1)
}

func TestWishlistLinkAccessMigration(t *testing.T) {
	f := newAccessFixture(t)
	db := stdlib.OpenDBFromPool(f.pool)
	defer db.Close()

	f.check(t, 2, "GET", guestItems+"1", "", 200)
	f.count(t, "SELECT count(*) FROM wishlist_access_list", 2)
	f.count(t, "SELECT count(*) FROM wishlist_link_access", 0)

	f.shared(t, 3, 1)
	f.shared(t, 3, 2)
	f.shared(t, 5, 1)
	f.check(t, 1, "DELETE", wishlist+"2", "", 204)
	f.count(t, "SELECT count(*) FROM wishlist_link_access WHERE list_id = 2", 0)
	f.exec(t, "DELETE FROM users WHERE id = 5")
	f.count(t, "SELECT count(*) FROM wishlist_link_access WHERE user_id = 5", 0)
	f.check(t, 3, "GET", guestItems+"1", "", 200)

	if err := goose.DownTo(db, "../../migrations", 3); err != nil {
		t.Fatal(err)
	}
	f.count(t, "SELECT count(*) FROM wishlist_access_list WHERE (list_id, owner_id, user_id) IN ((1, 1, 2), (3, 2, 1))", 2)
	f.count(t, "SELECT count(*) FROM pg_class WHERE oid IN (to_regclass('wishlist_link_access'), to_regclass('wishlist_guest_access'))", 0)

	if err := goose.UpTo(db, "../../migrations", 4); err != nil {
		t.Fatal(err)
	}
	f.check(t, 2, "GET", guestItems+"1", "", 200)
	f.count(t, "SELECT count(*) FROM wishlist_link_access", 0)
	f.check(t, 3, "GET", guestItems+"1", "", 404)
	f.shared(t, 3, 1)
	f.check(t, 3, "GET", guestItems+"1", "", 200)
}
