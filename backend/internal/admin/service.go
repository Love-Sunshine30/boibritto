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
	GetStats(ctx context.Context, since *time.Time) (PublicStatsResponse, error)
}

type adminStore interface {
	statsReader
	bookSearcher
}

type cachedStats struct {
	stats     PublicStatsResponse
	fetchedAt time.Time
}

type Service struct {
	books bookCoverSetter
	store adminStore

	publicMu    sync.Mutex
	publicCache map[string]cachedStats
	publicStats PublicStatsResponse
}

func NewService(books bookCoverSetter, store adminStore) *Service {
	return &Service{
		books:       books,
		store:       store,
		publicCache: make(map[string]cachedStats),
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
func (s *Service) GetPublicStats(ctx context.Context, period string) (PublicStatsResponse, error) {

	since, err := parsePeriod(period)
	if err != nil {
		return PublicStatsResponse{}, err
	}

	// Cache separately for each period.
	cacheKey := period

	s.publicMu.Lock()
	defer s.publicMu.Unlock()

	if cached, ok := s.publicCache[cacheKey]; ok {
		if time.Since(cached.fetchedAt) < publicStatsTTL {
			return cached.stats, nil
		}
	}

	refreshCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		3*time.Second,
	)
	defer cancel()

	full, err := s.store.GetStats(refreshCtx, since)

	if err != nil {
		if cached, ok := s.publicCache[cacheKey]; ok {
			return cached.stats, nil
		}
		return PublicStatsResponse{}, err
	}

	s.publicCache[cacheKey] = cachedStats{
		stats:     full,
		fetchedAt: time.Now(),
	}

	return full, nil
}

func (s *Service) SearchBooks(ctx context.Context, query string) ([]BookSearchResult, error) {
	query = strings.TrimSpace(query)

	if query == "" {
		return nil, fmt.Errorf("search query is required")
	}

	return s.store.SearchBooks(ctx, query)
}

func parsePeriod(period string) (*time.Time, error) {
	if period == "" {
		return nil, nil
	}

	var duration time.Duration

	switch period {
	case "24h":
		duration = 24 * time.Hour
	case "7d":
		duration = 7 * 24 * time.Hour
	case "30d":
		duration = 30 * 24 * time.Hour
	case "90d":
		duration = 90 * 24 * time.Hour
	case "1y":
		duration = 365 * 24 * time.Hour
	default:
		return nil, fmt.Errorf("invalid period: %s", period)
	}

	since := time.Now().Add(-duration)
	return &since, nil
}
