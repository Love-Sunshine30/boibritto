package messages

import (
	"context"
	"fmt"
	"slices"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"boibritto/internal/apperror"
)

type Store struct {
	client *firestore.Client
}

func NewStore(client *firestore.Client) *Store {
	return &Store{client: client}
}

type threadDoc struct {
	RequestID          int               `firestore:"requestId"`
	BookID             int               `firestore:"bookId"`
	BookTitle          string            `firestore:"bookTitle"`
	ParticipantIDs     []int             `firestore:"participantIds"`   // internal user IDs — backend convenience
	ParticipantUIDs    []string          `firestore:"participantUids"`  // Firebase UIDs — what Firestore security rules check
	ParticipantNames   map[string]string `firestore:"participantNames"` // keyed by internal ID as string
	LastMessagePreview string            `firestore:"lastMessagePreview"`
	LastMessageAt      time.Time         `firestore:"lastMessageAt"`
	CreatedAt          time.Time         `firestore:"createdAt"`
	UnreadCounts       map[string]int    `firestore:"unreadCounts"` // keyed by internal user ID as string
}

type messageDoc struct {
	SenderID  int       `firestore:"senderId"`
	Body      string    `firestore:"body"`
	CreatedAt time.Time `firestore:"createdAt"`
}

func threadDocID(requestID int) string {
	return fmt.Sprintf("%d", requestID)
}

func (s *Store) CreateThread(ctx context.Context, requestID, bookID int, bookTitle string,
	ownerID int, ownerUID, ownerName string, requesterID int, requesterUID, requesterName string) error {

	_, err := s.client.Collection("threads").Doc(threadDocID(requestID)).Set(ctx, threadDoc{
		RequestID:       requestID,
		BookID:          bookID,
		BookTitle:       bookTitle,
		ParticipantIDs:  []int{ownerID, requesterID},
		ParticipantUIDs: []string{ownerUID, requesterUID},
		ParticipantNames: map[string]string{
			fmt.Sprintf("%d", ownerID):     ownerName,
			fmt.Sprintf("%d", requesterID): requesterName,
		},
		UnreadCounts:  map[string]int{userKey(ownerID): 0, userKey(requesterID): 0},
		CreatedAt:     time.Now(),
		LastMessageAt: time.Now(),
	})
	if err != nil {
		return fmt.Errorf("creating thread: %w", err)
	}
	return nil
}

func (s *Store) getThreadDoc(ctx context.Context, requestID int) (threadDoc, error) {
	snap, err := s.client.Collection("threads").Doc(threadDocID(requestID)).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return threadDoc{}, apperror.ErrNotFound
		}
		return threadDoc{}, fmt.Errorf("getting thread: %w", err)
	}
	var t threadDoc
	if err := snap.DataTo(&t); err != nil {
		return threadDoc{}, fmt.Errorf("decoding thread: %w", err)
	}
	return t, nil
}

func (s *Store) GetThreadForParticipant(ctx context.Context, requestID int, firebaseUID string) (threadDoc, error) {
	t, err := s.getThreadDoc(ctx, requestID)
	if err != nil {
		return threadDoc{}, err
	}
	if !slices.Contains(t.ParticipantUIDs, firebaseUID) {
		return threadDoc{}, apperror.ErrForbidden
	}
	return t, nil
}

func (s *Store) SendMessage(ctx context.Context, requestID, senderID, recipientID int, body string) error {
	threadRef := s.client.Collection("threads").Doc(threadDocID(requestID))
	msgRef := threadRef.Collection("messages").NewDoc()
	now := time.Now()

	_, err := s.client.Batch().
		Create(msgRef, messageDoc{SenderID: senderID, Body: body, CreatedAt: now}).
		Update(threadRef, []firestore.Update{
			{Path: "lastMessagePreview", Value: body},
			{Path: "lastMessageAt", Value: now},
			{FieldPath: firestore.FieldPath{"unreadCounts", userKey(recipientID)}, Value: firestore.Increment(1)},
			{FieldPath: firestore.FieldPath{"unreadCounts", userKey(senderID)}, Value: 0},
		}).
		Commit(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return apperror.ErrNotFound
		}
		return fmt.Errorf("sending message: %w", err)
	}
	return nil
}

func (s *Store) ListThreadsForUser(ctx context.Context, firebaseUID string) ([]threadDoc, error) {
	iter := s.client.Collection("threads").
		Where("participantUids", "array-contains", firebaseUID).
		OrderBy("lastMessageAt", firestore.Desc).
		Documents(ctx)
	defer iter.Stop()

	var threads []threadDoc
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing threads: %w", err)
		}
		var t threadDoc
		if err := doc.DataTo(&t); err != nil {
			return nil, fmt.Errorf("decoding thread: %w", err)
		}
		threads = append(threads, t)
	}
	return threads, nil
}

func (s *Store) MarkRead(ctx context.Context, requestID, userID int) error {
	_, err := s.client.Collection("threads").Doc(threadDocID(requestID)).Update(ctx, []firestore.Update{
		{FieldPath: firestore.FieldPath{"unreadCounts", userKey(userID)}, Value: 0},
	})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return apperror.ErrNotFound
		}
		return fmt.Errorf("marking thread read: %w", err)
	}
	return nil
}

func userKey(userID int) string { return fmt.Sprintf("%d", userID) }
