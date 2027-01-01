package forum

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"boibritto/internal/apperror"
	"boibritto/internal/books"
)

type fakeForumStore struct {
	getRow    postRow
	getErr    error
	firstLike bool
	liked     [][2]int
	unliked   [][2]int
}

func (f *fakeForumStore) ListByBook(ctx context.Context, bookID, viewerID int, cursor *time.Time) ([]postRow, error) {
	return nil, nil
}
func (f *fakeForumStore) GetByID(ctx context.Context, id, viewerID int) (postRow, error) {
	return f.getRow, f.getErr
}
func (f *fakeForumStore) Insert(ctx context.Context, bookID, userID int, body string) (postRow, error) {
	return postRow{}, nil
}
func (f *fakeForumStore) Update(ctx context.Context, id, viewerID int, body string) (postRow, error) {
	return postRow{}, nil
}
func (f *fakeForumStore) Delete(ctx context.Context, id int) error { return nil }
func (f *fakeForumStore) Like(ctx context.Context, postID, userID int) (bool, error) {
	f.liked = append(f.liked, [2]int{postID, userID})
	return f.firstLike, nil
}
func (f *fakeForumStore) Unlike(ctx context.Context, postID, userID int) error {
	f.unliked = append(f.unliked, [2]int{postID, userID})
	return nil
}

type fakeBooks struct{}

func (fakeBooks) GetBookByID(ctx context.Context, id int) (books.Book, error) {
	return books.Book{ID: id, Title: "Dune"}, nil
}

type likeCall struct {
	authorID         int
	likerName, title string
	bookID, postID   int
}

type fakeNotifier struct{ calls chan likeCall }

func newFakeNotifier() *fakeNotifier { return &fakeNotifier{calls: make(chan likeCall, 4)} }

func (f *fakeNotifier) NotifyPostLiked(ctx context.Context, authorID int, likerName, bookTitle string, bookID, postID int) error {
	f.calls <- likeCall{authorID, likerName, bookTitle, bookID, postID}
	return nil
}

func newTestService(st *fakeForumStore, n Notifier) *Service {
	return NewService(st, fakeBooks{}, nil, n, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func expectNoNotification(t *testing.T, n *fakeNotifier) {
	t.Helper()
	select {
	case c := <-n.calls:
		t.Fatalf("unexpected notification: %+v", c)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLikePost_MissingPostIsNotFound(t *testing.T) {
	st := &fakeForumStore{getErr: apperror.ErrNotFound}
	err := newTestService(st, newFakeNotifier()).LikePost(context.Background(), 99, 1, "Rafi")

	if !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if len(st.liked) != 0 {
		t.Error("Like must not be called for a post that doesn't exist")
	}
}

func TestLikePost_RecordsLike(t *testing.T) {
	st := &fakeForumStore{getRow: postRow{ID: 5, UserID: 10}}
	if err := newTestService(st, newFakeNotifier()).LikePost(context.Background(), 5, 7, "Rafi"); err != nil {
		t.Fatal(err)
	}
	if len(st.liked) != 1 || st.liked[0] != [2]int{5, 7} {
		t.Errorf("liked = %v, want [[5 7]]", st.liked)
	}
}

func TestLikePost_FirstLikeNotifiesAuthor(t *testing.T) {
	st := &fakeForumStore{getRow: postRow{ID: 5, BookID: 3, UserID: 10}, firstLike: true}
	n := newFakeNotifier()
	if err := newTestService(st, n).LikePost(context.Background(), 5, 7, "Rafi"); err != nil {
		t.Fatal(err)
	}

	select {
	case c := <-n.calls:
		want := likeCall{authorID: 10, likerName: "Rafi", title: "Dune", bookID: 3, postID: 5}
		if c != want {
			t.Errorf("notification = %+v, want %+v", c, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("author was not notified")
	}
}

func TestLikePost_RepeatLikeDoesNotNotify(t *testing.T) {
	st := &fakeForumStore{getRow: postRow{ID: 5, UserID: 10}, firstLike: false}
	n := newFakeNotifier()
	if err := newTestService(st, n).LikePost(context.Background(), 5, 7, "Rafi"); err != nil {
		t.Fatal(err)
	}
	expectNoNotification(t, n)
}

func TestLikePost_OwnPostDoesNotNotify(t *testing.T) {
	st := &fakeForumStore{getRow: postRow{ID: 5, UserID: 7}, firstLike: true}
	n := newFakeNotifier()
	if err := newTestService(st, n).LikePost(context.Background(), 5, 7, "Rafi"); err != nil {
		t.Fatal(err)
	}
	expectNoNotification(t, n)
}

func TestUnlikePost_MissingPostIsNotFound(t *testing.T) {
	st := &fakeForumStore{getErr: apperror.ErrNotFound}
	err := newTestService(st, newFakeNotifier()).UnlikePost(context.Background(), 99, 1)

	if !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if len(st.unliked) != 0 {
		t.Error("Unlike must not be called for a post that doesn't exist")
	}
}
