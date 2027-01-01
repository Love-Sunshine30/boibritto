package admin

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{
		db: db,
	}
}

func (s *Store) GetStats(ctx context.Context, since *time.Time) (PublicStatsResponse, error) {
	var query string
	var args []any

	if since == nil {
		// All-time statistics
		query = `
			SELECT
				(SELECT COUNT(*) FROM users) AS total_users,
				(SELECT COUNT(*) FROM books) AS total_books,
				(SELECT COUNT(*) FROM borrow_requests) AS total_requests,
				(
					SELECT COUNT(*)
					FROM borrow_requests
					WHERE status IN ('active', 'returned')
				) AS accepted_requests
		`
	} else {
		query = `
			SELECT
				(SELECT COUNT(*) FROM users WHERE created_at >= $1) AS total_users,
				(SELECT COUNT(*) FROM books WHERE created_at >= $1) AS total_books,
				(SELECT COUNT(*) FROM borrow_requests WHERE accepted_at >= $1) AS total_requests,
				(
					SELECT COUNT(*)
					FROM borrow_requests
					WHERE status IN ('active', 'returned')
					AND created_at >= $1
				) AS accepted_requests
		`
		args = append(args, *since)
	}

	var stats PublicStatsResponse

	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&stats.TotalUsers,
		&stats.TotalBooks,
		&stats.TotalRequests,
		&stats.AcceptedRequests,
	)
	if err != nil {
		return PublicStatsResponse{}, fmt.Errorf("getting public stats: %w", err)
	}

	return stats, nil
}

func (s *Store) SearchBooks(ctx context.Context, query string) ([]BookSearchResult, error) {
	query = strings.TrimSpace(query)

	if query == "" {
		return nil, fmt.Errorf("search query cannot be empty")
	}

	const q = `
        SELECT
            id,
            title,
            COALESCE(author, ''),
            COALESCE(cover_url, '')
        FROM books
        WHERE title ILIKE '%' || $1 || '%'
        ORDER BY title ASC
        LIMIT 10
    `

	rows, err := s.db.QueryContext(ctx, q, query)
	if err != nil {
		return nil, fmt.Errorf("search books: %w", err)
	}
	defer rows.Close()

	results := make([]BookSearchResult, 0)

	for rows.Next() {
		var book BookSearchResult

		if err := rows.Scan(
			&book.ID,
			&book.Title,
			&book.Author,
			&book.CoverURL,
		); err != nil {
			return nil, fmt.Errorf("scan book search result: %w", err)
		}

		results = append(results, book)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate book search results: %w", err)
	}

	return results, nil
}
