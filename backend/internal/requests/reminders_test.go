package requests

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type fakeReminderStore struct {
	due      []DueReminder
	claimErr error
	released []int
}

func (f *fakeReminderStore) ClaimDueReminders(ctx context.Context, after time.Duration, limit int) ([]DueReminder, error) {
	d := f.due
	f.due = nil
	return d, f.claimErr
}

func (f *fakeReminderStore) ReleaseReminder(ctx context.Context, id int) error {
	f.released = append(f.released, id)
	return nil
}

type fakeReminderNotifier struct {
	NoopNotifier
	sent []int
	err  error
}

func (f *fakeReminderNotifier) NotifyReturnReminder(ctx context.Context, borrowerID int, bookTitle string, daysOut, requestID int) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, requestID)
	return nil
}

func newTestWorker(st *fakeReminderStore, n *fakeReminderNotifier) *ReminderWorker {
	return NewReminderWorker(st, n, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func dueFor(id int) DueReminder {
	return DueReminder{RequestID: id, BorrowerID: 7, BookTitle: "Dune", ActiveAt: time.Now().Add(-11 * 24 * time.Hour)}
}

func TestSendDue_NotifiesAndKeepsClaim(t *testing.T) {
	st := &fakeReminderStore{due: []DueReminder{dueFor(1)}}
	n := &fakeReminderNotifier{}
	newTestWorker(st, n).sendDue(context.Background())

	if len(n.sent) != 1 || n.sent[0] != 1 {
		t.Fatalf("sent = %v, want [1]", n.sent)
	}
	if len(st.released) != 0 {
		t.Errorf("released = %v, want none", st.released)
	}
}

func TestSendDue_ReleasesClaimWhenSendFails(t *testing.T) {
	st := &fakeReminderStore{due: []DueReminder{dueFor(1)}}
	n := &fakeReminderNotifier{err: errors.New("fcm down")}
	newTestWorker(st, n).sendDue(context.Background())

	if len(st.released) != 1 || st.released[0] != 1 {
		t.Fatalf("released = %v, want [1] so the next check retries", st.released)
	}
}

func TestSendDue_ClaimErrorSendsNothing(t *testing.T) {
	st := &fakeReminderStore{claimErr: errors.New("db down")}
	n := &fakeReminderNotifier{}
	newTestWorker(st, n).sendDue(context.Background())

	if len(n.sent) != 0 {
		t.Errorf("sent = %v, want none", n.sent)
	}
}
