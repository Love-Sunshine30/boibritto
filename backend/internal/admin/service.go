package admin

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"boibritto/internal/apperror"
	"boibritto/internal/books"
)

const publicStatsTTL = 60 * time.Second

type bookSearcher interface {
	SearchBooks(ctx context.Context, query string) ([]BookSearchResult, error)
}

type bookCoverSetter interface {
	SetCover(ctx context.Context, bookID int, coverURL string) (books.Book, error)
}

type statsReader interface {
	GetStats(ctx context.Context) (PublicStatsResponse, error)
}

type adminStore interface {
	statsReader
	bookSearcher
}

type Service struct {
	books bookCoverSetter
	store adminStore

	publicMu      sync.Mutex
	publicStats   PublicStatsResponse
	publicFetched time.Time
}

func NewService(books bookCoverSetter, store adminStore) *Service {
	return &Service{
		books: books,
		store: store,
	}
}

func (s *Service) SetBookCover(ctx context.Context, bookID int, coverURL string) (books.Book, error) {
	coverURL = strings.TrimSpace(coverURL)
	if coverURL == "" {
		return books.Book{}, fmt.Errorf("%w: cover_url is required", apperror.ErrValidation)
	}
	updated, err := s.books.SetCover(ctx, bookID, coverURL)
	if err != nil {
		return books.Book{}, fmt.Errorf("setting cover: %w", err)
	}
	return updated, nil
}

// GetPublicStats returns the landing-page numbers, cached for publicStatsTTL.
// The lock is held across the refresh, so a burst of visitors triggers one
// query rather than many.
func (s *Service) GetPublicStats(ctx context.Context) (PublicStatsResponse, error) {
	s.publicMu.Lock()
	defer s.publicMu.Unlock()

	if !s.publicFetched.IsZero() && time.Since(s.publicFetched) < publicStatsTTL {
		return s.publicStats, nil
	}

	// Detach from the caller's context: one visitor closing their tab
	// shouldn't fail the refresh for everyone waiting on the lock.
	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()

	full, err := s.store.GetStats(refreshCtx)

	if err != nil {
		if !s.publicFetched.IsZero() {
			return s.publicStats, nil // serve the last good numbers rather than failing a public page
		}
		return PublicStatsResponse{}, err
	}

	s.publicStats = PublicStatsResponse{
		TotalUsers:       full.TotalUsers,
		TotalBooks:       full.TotalBooks,
		TotalRequests:    full.TotalRequests,
		AcceptedRequests: full.AcceptedRequests,
	}
	s.publicFetched = time.Now()
	return s.publicStats, nil
}

func (s *Service) SearchBooks(ctx context.Context, query string) ([]BookSearchResult, error) {
	query = strings.TrimSpace(query)

	if query == "" {
		return nil, fmt.Errorf("search query is required")
	}

	return s.store.SearchBooks(ctx, query)
}
