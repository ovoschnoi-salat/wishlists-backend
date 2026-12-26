//go:build unit

package notifications

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFriendRequestNotifier_Send(t *testing.T) {
	t.Parallel()

	const token = "fixture"

	type input struct {
		apiURL   string
		event    FriendRequestEvent
		actor    Profile
		chatID   int64
		language string
	}

	tests := []struct {
		name    string
		setup   func(t *testing.T) input
		wantErr func(t *testing.T, err error)
	}{
		{
			name: "success",
			setup: func(t *testing.T) input {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != http.MethodPost || r.URL.RequestURI() != "/botfixture/sendMessage" {
						t.Errorf("unexpected Telegram request: %s %s", r.Method, r.URL.RequestURI())
					}
					if got := r.Header.Get("Content-Type"); got != "application/json" {
						t.Errorf("Content-Type = %q, want application/json", got)
					}

					var got map[string]any
					if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
						t.Errorf("decode Telegram request: %v", err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					want := map[string]any{
						"chat_id":    float64(2),
						"text":       `<a href="tg://user?id=1">Alice &amp; Bob</a> sent you a friend request`,
						"parse_mode": "HTML",
						"link_preview_options": map[string]any{
							"is_disabled": true,
						},
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("Telegram payload = %#v, want %#v", got, want)
					}
					io.WriteString(w, `{"ok":true}`)
				}))
				t.Cleanup(server.Close)

				return input{
					apiURL:   server.URL,
					event:    FriendRequestCreated,
					actor:    Profile{TelegramID: 1, DisplayedName: "Alice & Bob"},
					chatID:   2,
					language: "en",
				}
			},
			wantErr: func(t *testing.T, err error) {
				if err != nil {
					t.Errorf("Send returned %v, want nil", err)
				}
			},
		},
		{
			name: "malformed_endpoint",
			setup: func(t *testing.T) input {
				return input{
					apiURL:   "http://%",
					event:    FriendRequestCreated,
					actor:    Profile{TelegramID: 1},
					chatID:   2,
					language: "en",
				}
			},
			wantErr: func(t *testing.T, err error) {
				require.Error(t, err)
				assert.ErrorContains(t, err, "invalid URL escape", "Send returned wrong err")
			},
		},
		{
			name: "telegram_rejection_err",
			setup: func(t *testing.T) input {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					io.WriteString(w, `{"ok":false,"error_code":403,"description":"internal Telegram details"}`)
				}))
				t.Cleanup(server.Close)

				return input{
					apiURL:   server.URL,
					event:    FriendRequestCreated,
					actor:    Profile{TelegramID: 1},
					chatID:   2,
					language: "en",
				}
			},
			wantErr: func(t *testing.T, err error) {
				if !errors.Is(err, ErrForbidden) {
					t.Fatal("Send should wrap ErrForbidden")
				}
				if strings.Contains(err.Error(), "internal Telegram details") {
					t.Error("Send exposed the Telegram response description")
				}
			},
		},
		{
			name: "telegram_rate_limit_err",
			setup: func(t *testing.T) input {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusTooManyRequests)
				}))
				t.Cleanup(server.Close)

				return input{
					apiURL:   server.URL,
					event:    FriendRequestCreated,
					actor:    Profile{TelegramID: 1},
					chatID:   2,
					language: "en",
				}
			},
			wantErr: func(t *testing.T, err error) {
				if !errors.Is(err, ErrRateLimited) {
					t.Errorf("Send returned %v, want ErrRateLimited", err)
				}
			},
		},
		{
			name: "empty_telegram_response_err",
			setup: func(t *testing.T) input {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				}))
				t.Cleanup(server.Close)

				return input{
					apiURL:   server.URL,
					event:    FriendRequestCreated,
					actor:    Profile{TelegramID: 1},
					chatID:   2,
					language: "en",
				}
			},
			wantErr: func(t *testing.T, err error) {
				if !errors.Is(err, io.EOF) {
					t.Errorf("Send returned %v, want io.EOF", err)
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			in := test.setup(t)
			notifier := NewFriendRequestNotifier(token, in.apiURL)
			err := notifier.Send(t.Context(), in.event, in.actor, in.chatID, in.language)
			test.wantErr(t, err)
		})
	}
}
