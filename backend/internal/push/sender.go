package push

import (
	"context"
	"log/slog"

	"firebase.google.com/go/v4/messaging"
)

type Payload struct {
	Title string
	Body  string
	Data  map[string]string // arbitrary key-value data the client app can use for deep-linking
}

// Sender is the interface other domains (requests, messages) depend on —
// narrow, and deliberately doesn't expose *messaging.Client or any FCM-
// specific type, so those packages stay decoupled from the notification
// provider's implementation.
type Sender interface {
	Send(ctx context.Context, userID int, payload Payload) error
}

type FCMSender struct {
	client *messaging.Client
	store  *Store
	logger *slog.Logger
}

func NewFCMSender(client *messaging.Client, store *Store, logger *slog.Logger) *FCMSender {
	return &FCMSender{client: client, store: store, logger: logger}
}

// Send delivers to every device registered for this user. A failure on one
// device's token doesn't stop delivery to the user's other devices —
// each token's send result is handled independently.
func (s *FCMSender) Send(ctx context.Context, userID int, payload Payload) error {
	tokens, err := s.store.TokensForUser(ctx, userID)
	if err != nil {
		return err
	}
	if len(tokens) == 0 {
		// Not an error — the user just has no registered devices
		// (never opened the app, or never granted notification permission).
		return nil
	}

	const androidChannelID = "boibritto_default"
	for _, token := range tokens {
		msg := &messaging.Message{
			Token:        token,
			Notification: &messaging.Notification{Title: payload.Title, Body: payload.Body},
			Data:         payload.Data,
			Android: &messaging.AndroidConfig{
				Priority:     "high",
				Notification: &messaging.AndroidNotification{ChannelID: androidChannelID},
			},
		}
		if _, err := s.client.Send(ctx, msg); err != nil {
			if messaging.IsUnregistered(err) {
				// Permanently dead (app uninstalled / token expired): stop paying for it.
				if delErr := s.store.Unsubscribe(ctx, token); delErr != nil {
					s.logger.Error("failed to remove dead fcm token", "error", delErr, "user_id", userID)
				} else {
					s.logger.Info("removed unregistered fcm token", "user_id", userID, "token_suffix", lastN(token, 8))
				}
				continue
			}
			s.logger.Error("fcm send failed", "error", err, "user_id", userID, "token_suffix", lastN(token, 8))
		}
	}
	return nil
}

func lastN(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
