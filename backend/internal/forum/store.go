package forum

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"boibritto/internal/apperror"
	"boibritto/internal/platform/postgres"
)

const pageSize = 20

type postRow struct {
	ID        int
	BookID    int
	UserID    int
	UserName  string
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
	LikeCount int
	LikedByMe bool
}

type Store struct {
	db postgres.Querier
}

func NewStore(db postgres.Querier) *Store {
	return &Store{db: db}
}

// postSelect is shared by every query that returns a post, so the column list
// and scanPost cannot drift apart. $1 is always the viewer's user ID.
const postSelect = `
	SELECT p.id, p.book_id, p.user_id, u.name, p.body, p.created_at, p.updated_at,
	       (SELECT count(*) FROM forum_post_likes l WHERE l.post_id = p.id),
	       EXISTS (SELECT 1 FROM forum_post_likes l WHERE l.post_id = p.id AND l.user_id = $1)
	FROM book_forum_posts p
	JOIN users u ON u.id = p.user_id
`

func scanPost(row interface{ Scan(dest ...any) error }) (postRow, error) {
	var p postRow
	err := row.Scan(&p.ID, &p.BookID, &p.UserID, &p.UserName, &p.Body,
		&p.CreatedAt, &p.UpdatedAt, &p.LikeCount, &p.LikedByMe)
	return p, err
}

func (s *Store) ListByBook(ctx context.Context, bookID, viewerID int, cursor *time.Time) ([]postRow, error) {
	rows, err := s.db.QueryContext(ctx, postSelect+`
		WHERE p.book_id = $2 AND ($3::timestamptz IS NULL OR p.created_at < $3)
		ORDER BY p.created_at DESC
		LIMIT $4
	`, viewerID, bookID, cursor, pageSize)
	if err != nil {
		return nil, fmt.Errorf("querying forum posts: %w", err)
	}
	defer rows.Close()

	var posts []postRow
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning forum post: %w", err)
		}
		posts = append(posts, p)
	}
	return posts, rows.Err()
}

func (s *Store) GetByID(ctx context.Context, id, viewerID int) (postRow, error) {
	p, err := scanPost(s.db.QueryRowContext(ctx, postSelect+` WHERE p.id = $2`, viewerID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return postRow{}, apperror.ErrNotFound
	}
	if err != nil {
		return postRow{}, fmt.Errorf("querying forum post: %w", err)
	}
	return p, nil
}

// Insert returns the new post as seen by its author.
func (s *Store) Insert(ctx context.Context, bookID, userID int, body string) (postRow, error) {
	var id int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO book_forum_posts (book_id, user_id, body)
		VALUES ($1, $2, $3)
		RETURNING id
	`, bookID, userID, body).Scan(&id)
	if err != nil {
		return postRow{}, fmt.Errorf("inserting forum post: %w", err)
	}
	return s.GetByID(ctx, id, userID)
}

func (s *Store) Update(ctx context.Context, id, viewerID int, body string) (postRow, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE book_forum_posts SET body = $1, updated_at = now() WHERE id = $2
	`, body, id)
	if err != nil {
		return postRow{}, fmt.Errorf("updating forum post: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return postRow{}, fmt.Errorf("checking update result: %w", err)
	}
	if rows == 0 {
		return postRow{}, apperror.ErrNotFound
	}
	return s.GetByID(ctx, id, viewerID)
}

func (s *Store) Delete(ctx context.Context, id int) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM book_forum_posts WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting forum post: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking delete result: %w", err)
	}
	if rows == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

// Like is idempotent: liking twice leaves a single row.
// Like is idempotent. It returns true only the first time this user has ever
// liked this post, which is when the author should be notified. A like that
// already exists, or one re-added after an unlike, returns false.
func (s *Store) Like(ctx context.Context, postID, userID int) (bool, error) {
	var first bool
	err := s.db.QueryRowContext(ctx, `
		WITH ins AS (
			INSERT INTO forum_post_likes (post_id, user_id)
			VALUES ($1::int, $2::int)
			ON CONFLICT DO NOTHING
			RETURNING 1
		), note AS (
			INSERT INTO forum_like_notifications (post_id, user_id)
			SELECT $1::int, $2::int FROM ins
			ON CONFLICT DO NOTHING
			RETURNING 1
		)
		SELECT EXISTS (SELECT 1 FROM note)
	`, postID, userID).Scan(&first)
	if err != nil {
		return false, fmt.Errorf("liking forum post: %w", err)
	}
	return first, nil
}

// Unlike is idempotent: removing a like that isn't there is not an error.
func (s *Store) Unlike(ctx context.Context, postID, userID int) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM forum_post_likes WHERE post_id = $1 AND user_id = $2`, postID, userID)
	if err != nil {
		return fmt.Errorf("unliking forum post: %w", err)
	}
	return nil
}
