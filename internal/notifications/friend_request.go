package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

//go:generate mockgen -source=$GOFILE -package=mocks -destination=mocks/service_mocks.go

const TelegramBotAPIURL = "https://api.telegram.org"

type FriendRequestEvent string

const (
	FriendRequestCreated  FriendRequestEvent = "created"
	FriendRequestAccepted FriendRequestEvent = "accepted"
)

type Profile struct {
	TelegramID    int64
	Username      string
	DisplayedName string
}

type FriendRequestNotifier struct {
	client   *http.Client
	endpoint string
}

func NewFriendRequestNotifier(token, apiURL string) *FriendRequestNotifier {
	return &FriendRequestNotifier{
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		endpoint: strings.TrimRight(apiURL, "/") + "/bot" + token + "/sendMessage",
	}
}

type telegramMessage struct {
	ChatID             int64               `json:"chat_id"`
	Text               string              `json:"text"`
	ParseMode          string              `json:"parse_mode"`
	LinkPreviewOptions telegramLinkPreview `json:"link_preview_options"`
}

type telegramLinkPreview struct {
	IsDisabled bool `json:"is_disabled"`
}

var (
	ErrForbidden           = errors.New("forbidden")
	ErrRateLimited         = errors.New("rate_limited")
	ErrTelegramUnavailable = errors.New("telegram_unavailable")
	ErrTelegramRejected    = errors.New("telegram_rejected")
)

// Send sends message to user
func (n *FriendRequestNotifier) Send(ctx context.Context, event FriendRequestEvent, actor Profile, chatID int64, language string) error {
	payload, err := json.Marshal(telegramMessage{
		ChatID:             chatID,
		Text:               friendRequestText(event, actor, language),
		ParseMode:          "HTML",
		LinkPreviewOptions: telegramLinkPreview{IsDisabled: true},
	})
	if err != nil {
		return fmt.Errorf("encode Telegram message: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build Telegram request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("send Telegram request: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Telegram HTTP status %d: %w", res.StatusCode, telegramFailure(res.StatusCode))
	}
	var result struct {
		OK        bool `json:"ok"`
		ErrorCode int  `json:"error_code"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&result); err != nil {
		return fmt.Errorf("decode Telegram response: %w", err)
	}
	if !result.OK {
		return fmt.Errorf("Telegram API error %d: %w", result.ErrorCode, telegramFailure(result.ErrorCode))
	}
	return nil
}

func telegramFailure(status int) error {
	switch {
	case status == http.StatusForbidden:
		return ErrForbidden
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	case status >= 500 && status < 600:
		return ErrTelegramUnavailable
	default:
		return ErrTelegramRejected
	}
}

var telegramUsername = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

func friendRequestText(event FriendRequestEvent, actor Profile, language string) string {
	link := "tg://user?id=" + strconv.FormatInt(actor.TelegramID, 10)
	if telegramUsername.MatchString(actor.Username) {
		link = "https://t.me/" + actor.Username + "?profile"
	}

	name := strings.TrimSpace(actor.DisplayedName)
	if name == "" {
		name = actor.Username
	}
	if name == "" {
		name = "Telegram user"
		if language == "ru" {
			name = "Пользователь Telegram"
		}
	}
	profile := fmt.Sprintf(`<a href="%s">%s</a>`, link, html.EscapeString(name))
	if language == "ru" {
		if event == FriendRequestAccepted {
			return "Ваша заявка в друзья принята. Вы и " + profile + " теперь друзья."
		}
		return "У вас новая заявка в друзья. Отправитель — " + profile + "."
	}
	if event == FriendRequestAccepted {
		return profile + " accepted your friend request"
	}
	return profile + " sent you a friend request"
}
