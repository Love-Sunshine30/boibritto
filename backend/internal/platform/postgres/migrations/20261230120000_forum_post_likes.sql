-- +goose Up
CREATE TABLE forum_post_likes (
    post_id    INTEGER NOT NULL REFERENCES book_forum_posts(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

-- +goose Down
DROP TABLE IF EXISTS forum_post_likes;