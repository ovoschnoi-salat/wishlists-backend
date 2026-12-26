//go:build integration

package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"backend/internal/notifications"
	"backend/internal/subcodeErrors/codes"
)

type telegramStubMessage struct {
	ChatID             int64  `json:"chat_id"`
	Text               string `json:"text"`
	ParseMode          string `json:"parse_mode"`
	LinkPreviewOptions struct {
		IsDisabled bool `json:"is_disabled"`
	} `json:"link_preview_options"`
}

type telegramStub struct {
	notifier *notifications.FriendRequestNotifier
	messages chan telegramStubMessage
}

func newTelegramStub(t *testing.T, reply http.HandlerFunc) telegramStub {
	t.Helper()
	messages := make(chan telegramStubMessage, 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message telegramStubMessage
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Errorf("decode Telegram message: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/botfixture/sendMessage" ||
			r.Header.Get("Content-Type") != "application/json" || message.ParseMode != "HTML" ||
			!message.LinkPreviewOptions.IsDisabled {
			t.Error("unexpected Telegram request")
		}
		messages <- message
		if reply != nil {
			reply(w, r)
			return
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	t.Cleanup(server.Close)

	notifier := notifications.NewFriendRequestNotifier("fixture", server.URL)
	return telegramStub{notifier: notifier, messages: messages}
}

func (s telegramStub) expect(t *testing.T, chatID int64, text string) {
	t.Helper()
	select {
	case message := <-s.messages:
		if message.ChatID != chatID || message.Text != text {
			t.Fatalf("Telegram message = (%d, %q), want (%d, %q)", message.ChatID, message.Text, chatID, text)
		}
	default:
		t.Fatal("expected a Telegram message")
	}
}

func (s telegramStub) expectNone(t *testing.T) {
	t.Helper()
	select {
	case message := <-s.messages:
		t.Fatalf("unexpected Telegram message to %d: %s", message.ChatID, message.Text)
	default:
	}
}

func TestFriendRequestNotifications(t *testing.T) {
	t.Run("created once with a Russian message and escaped name", func(t *testing.T) {
		const savedRequest = "SELECT count(*) FROM friends_requests WHERE user_id_from = 4 AND user_id_to = 5"
		committed := make(chan bool, 1)
		var f accessFixture
		stub := newTelegramStub(t, func(w http.ResponseWriter, r *http.Request) {
			var count int
			err := f.pool.QueryRow(r.Context(), savedRequest).Scan(&count)
			committed <- err == nil && count == 1
			fmt.Fprint(w, `{"ok":true}`)
		})
		f = newAccessFixtureWithNotifier(t, stub.notifier)
		f.exec(t, `UPDATE users SET displayed_name = 'Анна <A> & "B"' WHERE id = 4;
			UPDATE users SET language = 'ru' WHERE id = 5`)

		rec := f.check(t, 4, "POST", sendFriend+"5", "", 204)
		if rec.Body.Len() != 0 {
			t.Fatal("creation should return an empty response")
		}
		stub.expect(t, 5, `У вас новая заявка в друзья. Отправитель — <a href="https://t.me/user4?profile">Анна &lt;A&gt; &amp; &#34;B&#34;</a>.`)
		if !<-committed {
			t.Fatal("the request was not visible from a separate connection during delivery")
		}
		f.check(t, 4, "POST", sendFriend+"5", "", 204)
		f.count(t, savedRequest, 1)
		stub.expectNone(t)
	})

	for _, tt := range []struct {
		name     string
		path     string
		username string
		language string
		want     string
	}{
		{
			name: "explicit acceptance with unknown language",
			path: accept + "4", username: "", language: "zz",
			want: `<a href="tg://user?id=5">Boris</a> accepted your friend request`,
		},
		{
			name: "reciprocal request with a Russian acceptance",
			path: sendFriend + "4", username: "user5", language: "ru",
			want: `Ваша заявка в друзья принята. Вы и <a href="https://t.me/user5?profile">Boris</a> теперь друзья.`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := newTelegramStub(t, nil)
			f := newAccessFixtureWithNotifier(t, stub.notifier)
			f.exec(t, `UPDATE users SET language = $1 WHERE id = 4`, tt.language)
			f.exec(t, `UPDATE users SET displayed_name = 'Boris', username = $1 WHERE id = 5`, tt.username)
			f.check(t, 4, "POST", sendFriend+"5", "", 204)
			stub.expect(t, 5, `<a href="https://t.me/user4?profile">Test</a> sent you a friend request`)

			rec := f.requestAs(5, tt.username, "POST", tt.path, "")
			if rec.Code != 204 || rec.Body.Len() != 0 {
				t.Fatalf("acceptance = %d %q, want empty 204", rec.Code, rec.Body.String())
			}
			stub.expect(t, 4, tt.want)
			f.count(t, "SELECT count(*) FROM friends WHERE (user_id, friend_id) IN ((4, 5), (5, 4))", 2)
			f.count(t, "SELECT count(*) FROM friends_requests", 0)

			rec = f.check(t, 5, "POST", accept+"4", "", 404)
			expectResponseCode(t, rec, codes.FriendNotFoundErrCode)
			f.check(t, 5, "POST", sendFriend+"4", "", 204)
			stub.expectNone(t)
		})
	}

	t.Run("denied operations and declined requests", func(t *testing.T) {
		stub := newTelegramStub(t, nil)
		f := newAccessFixtureWithNotifier(t, stub.notifier)
		f.exec(t, "UPDATE users SET open_to_requests = false WHERE id = 5")
		rec := f.check(t, 4, "POST", sendFriend+"5", "", 404)
		expectResponseCode(t, rec, codes.FriendNotFoundErrCode)
		rec = f.check(t, 4, "POST", sendFriend+"4", "", 400)
		expectResponseCode(t, rec, codes.CantSendRequestToYourselfErrCode)
		f.check(t, 1, "POST", sendFriend+"2", "", 204)
		f.exec(t, "INSERT INTO friends_requests (user_id_from, user_id_to) VALUES (4, 5), (2, 1)")
		f.check(t, 1, "POST", accept+"2", "", 204)
		f.check(t, 5, "POST", "/api/user/friend/request/deny?friend_id=4", "", 204)
		f.count(t, "SELECT count(*) FROM friends_requests", 0)
		f.count(t, "SELECT count(*) FROM friends", 2)
		stub.expectNone(t)
	})

	t.Run("creation and acceptance roll back on commit failure", func(t *testing.T) {
		stub := newTelegramStub(t, nil)
		f := newAccessFixtureWithNotifier(t, stub.notifier)
		f.exec(t, `CREATE FUNCTION fail_commit() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN RAISE EXCEPTION 'test commit failure'; END; $$;
			CREATE CONSTRAINT TRIGGER fail_request_commit AFTER INSERT ON friends_requests
			DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fail_commit();
			CREATE CONSTRAINT TRIGGER fail_friend_commit AFTER INSERT ON friends
			DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fail_commit();`)
		rec := f.check(t, 4, "POST", sendFriend+"5", "", 500)
		expectResponseCode(t, rec, codes.InternalErrCode)
		f.count(t, "SELECT count(*) FROM friends_requests", 0)
		f.exec(t, `DROP TRIGGER fail_request_commit ON friends_requests;
			INSERT INTO friends_requests (user_id_from, user_id_to) VALUES (4, 5)`)
		rec = f.check(t, 5, "POST", accept+"4", "", 500)
		expectResponseCode(t, rec, codes.InternalErrCode)
		f.count(t, "SELECT count(*) FROM friends_requests WHERE user_id_from = 4 AND user_id_to = 5", 1)
		f.count(t, "SELECT count(*) FROM friends WHERE user_id IN (4, 5)", 0)
		stub.expectNone(t)
	})

	t.Run("parallel requests notify only on committed transitions", func(t *testing.T) {
		stub := newTelegramStub(t, nil)
		f := newAccessFixtureWithNotifier(t, stub.notifier)
		start := make(chan struct{})
		results := make(chan int, 2)
		for range 2 {
			go func() {
				<-start
				results <- f.request(4, "POST", sendFriend+"5", "").Code
			}()
		}
		close(start)
		for range 2 {
			if status := <-results; status != 204 {
				t.Fatalf("parallel creation status = %d, want 204", status)
			}
		}
		stub.expect(t, 5, `<a href="https://t.me/user4?profile">Test</a> sent you a friend request`)
		f.count(t, "SELECT count(*) FROM friends_requests", 1)
		stub.expectNone(t)

		acceptStart := make(chan struct{})
		for _, path := range []string{accept + "4", sendFriend + "4"} {
			go func() {
				<-acceptStart
				results <- f.request(5, "POST", path, "").Code
			}()
		}
		close(acceptStart)
		for range 2 {
			if status := <-results; status != 204 && status != 404 {
				t.Fatalf("parallel acceptance status = %d, want 204 or 404", status)
			}
		}
		stub.expect(t, 4, `<a href="https://t.me/user5?profile">Test</a> accepted your friend request`)
		stub.expectNone(t)
		f.count(t, "SELECT count(*) FROM friends_requests", 0)
		f.count(t, "SELECT count(*) FROM friends WHERE (user_id, friend_id) IN ((4, 5), (5, 4))", 2)
	})
}

func TestFriendRequestNotificationDeliveryFailure(t *testing.T) {
	for _, tt := range []struct {
		name     string
		disabled bool
		status   int
		reply    string
		timeout  bool
	}{
		{name: "disabled", disabled: true, status: 200, reply: `{"ok":true}`},
		{name: "bot cannot write", status: 403, reply: `{"ok":false,"error_code":403}`},
		{name: "Telegram unavailable", status: 502},
		{name: "Telegram rejected the request", status: 200, reply: `{"ok":false,"error_code":400}`},
		{name: "delivery timeout", timeout: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := newTelegramStub(t, func(w http.ResponseWriter, r *http.Request) {
				if tt.timeout {
					select {
					case <-r.Context().Done():
					case <-time.After(3 * time.Second):
						t.Error("Telegram request was not canceled")
					}
					return
				}
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.reply)
			})
			notifier := stub.notifier
			if tt.disabled {
				notifier = nil
			}
			f := newAccessFixtureWithNotifier(t, notifier)
			f.exec(t, "INSERT INTO friends_requests (user_id_from, user_id_to) VALUES (4, 5)")

			start := time.Now()
			rec := f.check(t, 5, "POST", accept+"4", "", 204)
			elapsed := time.Since(start)
			if rec.Body.Len() != 0 {
				t.Fatal("acceptance should return an empty response")
			}
			if tt.timeout && (elapsed < 850*time.Millisecond || elapsed > 1500*time.Millisecond) {
				t.Fatalf("acceptance took %v, want about one second", elapsed)
			}
			if !tt.disabled {
				stub.expect(t, 4, `<a href="https://t.me/user5?profile">Test</a> accepted your friend request`)
			}
			stub.expectNone(t)
			f.count(t, "SELECT count(*) FROM friends_requests", 0)
			f.count(t, "SELECT count(*) FROM friends WHERE (user_id, friend_id) IN ((4, 5), (5, 4))", 2)
		})
	}
}
