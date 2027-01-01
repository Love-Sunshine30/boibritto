package forum

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"boibritto/internal/apperror"
	"boibritto/internal/books"
)

type forumStore interface {
	ListByBook(ctx context.Context, bookID, viewerID int, cursor *time.Time) ([]postRow, error)
	GetByID(ctx context.Context, id, viewerID int) (postRow, error)
	Insert(ctx context.Context, bookID, userID int, body string) (postRow, error)
	Update(ctx context.Context, id, viewerID int, body string) (postRow, error)
	Delete(ctx context.Context, id int) error
	Like(ctx context.Context, postID, userID int) (bool, error)
	Unlike(ctx context.Context, postID, userID int) error
}

type Notifier interface {
	NotifyPostLiked(ctx context.Context, authorID int, likerName, bookTitle string, bookID, postID int) error
}

type bookExists interface {
	GetBookByID(ctx context.Context, id int) (books.Book, error)
}

type profileChecker interface {
	IsProfileComplete(ctx context.Context, userID int) (bool, error)
}

type Service struct {
	store    forumStore
	books    bookExists
	profile  profileChecker
	notifier Notifier
	logger   *slog.Logger
}

func NewService(store forumStore, books bookExists, profile profileChecker, notifier Notifier, logger *slog.Logger) *Service {
	return &Service{store: store, books: books, profile: profile, notifier: notifier, logger: logger}
}

func (s *Service) ListPosts(ctx context.Context, bookID, viewerID int, cursor *time.Time) ([]Post, *time.Time, error) {
	rows, err := s.store.ListByBook(ctx, bookID, viewerID, cursor)
	if err != nil {
		return nil, nil, fmt.Errorf("listing forum posts: %w", err)
	}
	posts := make([]Post, len(rows))
	for i, r := range rows {
		posts[i] = toPost(r)
	}
	var next *time.Time
	if len(rows) == pageSize {
		next = &rows[len(rows)-1].CreatedAt
	}
	return posts, next, nil
}

func (s *Service) CreatePost(ctx context.Context, bookID, userID int, body string) (Post, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return Post{}, fmt.Errorf("%w: post cannot be empty", apperror.ErrValidation)
	}
	if len(body) > 3000 {
		return Post{}, fmt.Errorf("%w: post is too long", apperror.ErrValidation)
	}

	complete, err := s.profile.IsProfileComplete(ctx, userID)
	if err != nil {
		return Post{}, fmt.Errorf("checking profile: %w", err)
	}
	if !complete {
		return Post{}, fmt.Errorf("%w: complete your profile before posting", apperror.ErrForbidden)
	}

	if _, err := s.books.GetBookByID(ctx, bookID); err != nil {
		return Post{}, fmt.Errorf("looking up book: %w", err)
	}

	row, err := s.store.Insert(ctx, bookID, userID, body)
	if err != nil {
		return Post{}, fmt.Errorf("creating post: %w", err)
	}
	return toPost(row), nil
}

func (s *Service) UpdatePost(ctx context.Context, postID, callerID int, body string) (Post, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return Post{}, fmt.Errorf("%w: post cannot be empty", apperror.ErrValidation)
	}

	existing, err := s.store.GetByID(ctx, postID, callerID)
	if err != nil {
		return Post{}, fmt.Errorf("looking up post: %w", err)
	}
	if existing.UserID != callerID {
		return Post{}, fmt.Errorf("%w: you can only edit your own posts", apperror.ErrForbidden)
	}

	row, err := s.store.Update(ctx, postID, callerID, body)
	if err != nil {
		return Post{}, fmt.Errorf("updating post: %w", err)
	}
	return toPost(row), nil
}

func (s *Service) DeletePost(ctx context.Context, postID, callerID int) error {
	existing, err := s.store.GetByID(ctx, postID, callerID)
	if err != nil {
		return fmt.Errorf("looking up post: %w", err)
	}
	if existing.UserID != callerID {
		return fmt.Errorf("%w: you can only delete your own posts", apperror.ErrForbidden)
	}
	return s.store.Delete(ctx, postID)
}

func (s *Service) LikePost(ctx context.Context, postID, userID int, likerName string) error {
	post, err := s.store.GetByID(ctx, postID, userID)
	if err != nil {
		return fmt.Errorf("looking up post: %w", err)
	}
	first, err := s.store.Like(ctx, postID, userID)
	if err != nil {
		return err
	}
	if first && post.UserID != userID { // never notify someone about liking their own post
		s.notifyLike(ctx, post, likerName)
	}
	return nil
}

// notifyLike runs off the request path, detached from the request's
// cancellation, so a slow push never delays the like itself.
func (s *Service) notifyLike(ctx context.Context, post postRow, likerName string) {
	detached := context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(detached, 10*time.Second)
		defer cancel()

		title := "a book"
		if book, err := s.books.GetBookByID(ctx, post.BookID); err == nil {
			title = book.Title
		}
		if err := s.notifier.NotifyPostLiked(ctx, post.UserID, likerName, title, post.BookID, post.ID); err != nil {
			s.logger.Error("post-like notification failed", "error", err, "post_id", post.ID)
		}
	}()
}

func (s *Service) UnlikePost(ctx context.Context, postID, userID int) error {
	if _, err := s.store.GetByID(ctx, postID, userID); err != nil {
		return fmt.Errorf("looking up post: %w", err)
	}
	return s.store.Unlike(ctx, postID, userID)
}

func toPost(r postRow) Post {
	return Post{
		ID: r.ID, BookID: r.BookID, UserID: r.UserID, UserName: r.UserName,
		Body: r.Body, Edited: r.UpdatedAt.After(r.CreatedAt),
		LikeCount: r.LikeCount, LikedByMe: r.LikedByMe,
		CreatedAt: r.CreatedAt,
	}
}
