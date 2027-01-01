-- +goose Up
CREATE TABLE forum_like_notifications (
    post_id     INTEGER NOT NULL REFERENCES book_forum_posts(id) ON DELETE CASCADE,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    notified_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

-- Likes that already exist were never announced; don't announce them if re-liked.
INSERT INTO forum_like_notifications (post_id, user_id)
SELECT post_id, user_id FROM forum_post_likes
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS forum_like_notifications;