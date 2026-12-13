package messages

import (
	"context"
	"fmt"
	"strings"

	"boibritto/internal/apperror"
	"boibritto/internal/domain"
)

// Notifier — same decoupling pattern as requests.Notifier: messages declares
// what it needs, push provides an adapter satisfying it structurally.
type Notifier interface {
	NotifyNewMessage(ctx context.Context, recipientUserID int, senderName, preview string, requestID int) error
}

// userLookup — satisfied structurally by *profile.Store, which already has
// GetUserByID. messages -> profile -> auth is a one-way chain, no cycle.
type userLookup interface {
	GetUserByID(ctx context.Context, userID int) (*domain.User, error)
}

type messageStore interface {
	CreateThread(ctx context.Context, requestID, bookID int, bookTitle string,
		ownerID int, ownerUID, ownerName string, requesterID int, requesterUID, requesterName string) error
	GetThreadForParticipant(ctx context.Context, requestID int, firebaseUID string) (threadDoc, error)
	SendMessage(ctx context.Context, requestID, senderID, recipientID int, body string) error
	MarkRead(ctx context.Context, requestID, userID int) error
	ListThreadsForUser(ctx context.Context, firebaseUID string) ([]threadDoc, error)
}

type Service struct {
	store    messageStore
	users    userLookup
	notifier Notifier
}

func NewService(store messageStore, users userLookup, notifier Notifier) *Service {
	return &Service{store: store, users: users, notifier: notifier}
}

// CreateThread — called by requests.Service the moment a request is
// accepted. Resolves both participants' Firebase UIDs/names itself, so
// requests never needs to know Firebase UIDs exist.
func (s *Service) CreateThread(ctx context.Context, requestID, bookID int, bookTitle string, ownerID, requesterID int) error {
	owner, err := s.users.GetUserByID(ctx, ownerID)
	if err != nil {
		return fmt.Errorf("looking up owner: %w", err)
	}
	requester, err := s.users.GetUserByID(ctx, requesterID)
	if err != nil {
		return fmt.Errorf("looking up requester: %w", err)
	}

	return s.store.CreateThread(ctx, requestID, bookID, bookTitle,
		ownerID, owner.FirebaseUID, owner.Name,
		requesterID, requester.FirebaseUID, requester.Name)
}

func (s *Service) SendMessage(ctx context.Context, requestID, senderID int, senderFirebaseUID, senderName, body string) (MessageResponse, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return MessageResponse{}, fmt.Errorf("%w: message cannot be empty", apperror.ErrValidation)
	}
	if len(body) > 2000 {
		return MessageResponse{}, fmt.Errorf("%w: message too long", apperror.ErrValidation)
	}

	thread, err := s.store.GetThreadForParticipant(ctx, requestID, senderFirebaseUID)
	if err != nil {
		return MessageResponse{}, fmt.Errorf("checking participation: %w", err)
	}
	recipientID := otherParticipant(thread.ParticipantIDs, senderID)
	if recipientID == 0 {
		return MessageResponse{}, fmt.Errorf("thread %d has no other participant", requestID)
	}

	if err := s.store.SendMessage(ctx, requestID, senderID, recipientID, body); err != nil {
		return MessageResponse{}, fmt.Errorf("sending message: %w", err)
	}

	go s.notifyOtherParticipant(context.Background(), requestID, recipientID, senderName, body)

	return MessageResponse{SenderID: senderID, Body: body}, nil
}

func otherParticipant(ids []int, senderID int) int {
	for _, id := range ids {
		if id != senderID {
			return id
		}
	}
	return 0 // shouldn't happen for a 2-person thread; worth logging if it does
}

func (s *Service) notifyOtherParticipant(ctx context.Context, requestID int, recipientID int, senderName, body string) {
	// Implementation detail: needs the other participant's internal ID,
	// which requires exposing it from the store. Kept simple here —
	// a fuller version would have IsParticipant's underlying lookup
	// also return both participant IDs so this doesn't re-fetch.
	_ = s.notifier.NotifyNewMessage(ctx, recipientID, senderName, body, requestID)
}

func (s *Service) ListThreads(ctx context.Context, firebaseUID string, callerID int) ([]ThreadSummary, error) {
	threads, err := s.store.ListThreadsForUser(ctx, firebaseUID)
	if err != nil {
		return nil, fmt.Errorf("listing threads: %w", err)
	}

	summaries := make([]ThreadSummary, 0, len(threads))
	for _, t := range threads {
		otherID := otherParticipant(t.ParticipantIDs, callerID)
		summaries = append(summaries, ThreadSummary{
			RequestID:          t.RequestID,
			BookTitle:          t.BookTitle,
			OtherParticipantID: otherID,
			OtherParticipant:   t.ParticipantNames[userKey(otherID)],
			LastMessagePreview: t.LastMessagePreview,
			LastMessageAt:      t.LastMessageAt,
			UnreadCount:        t.UnreadCounts[userKey(callerID)],
		})
	}
	return summaries, nil
}

func (s *Service) MarkRead(ctx context.Context, requestID, userID int, firebaseUID string) error {
	if _, err := s.store.GetThreadForParticipant(ctx, requestID, firebaseUID); err != nil {
		return fmt.Errorf("checking participation: %w", err)
	}
	return s.store.MarkRead(ctx, requestID, userID)
}
