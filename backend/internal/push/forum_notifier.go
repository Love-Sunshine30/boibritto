package push

import (
	"context"
	"fmt"
)

type ForumNotifier struct{ sender Sender }

func NewForumNotifier(sender Sender) *ForumNotifier { return &ForumNotifier{sender: sender} }

// NotifyPostLiked tells a post's author that someone liked it.
func (n *ForumNotifier) NotifyPostLiked(ctx context.Context, authorID int, likerName, bookTitle string, bookID, postID int) error {
	return n.sender.Send(ctx, authorID, Payload{
		Title: "New like on your post",
		Body:  fmt.Sprintf("%s liked your post about \"%s\"", displayName(likerName), bookTitle),
		Data: map[string]string{
			"type":    "post_liked",
			"book_id": fmt.Sprintf("%d", bookID),
			"post_id": fmt.Sprintf("%d", postID),
		},
	})
}
