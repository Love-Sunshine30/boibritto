package requests

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

const (
	// ReturnReminderAfter is how long a loan can be active before the borrower is nudged.
	ReturnReminderAfter   = 10 * 24 * time.Hour
	reminderCheckInterval = 30 * time.Minute
	reminderBatchSize     = 100
)

type DueReminder struct {
	RequestID  int
	BorrowerID int
	BookTitle  string
	ActiveAt   time.Time
}

// ClaimDueReminders atomically marks due loans as reminded and returns them.
// FOR UPDATE SKIP LOCKED plus the same-statement update means a loan is
// handed out once, even with several instances or overlapping runs.
func (s *Store) ClaimDueReminders(ctx context.Context, after time.Duration, limit int) ([]DueReminder, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH due AS (
			SELECT id FROM borrow_requests
			WHERE status = $1
			  AND return_reminder_sent_at IS NULL
			  AND active_at <= now() - make_interval(secs => $2::float8)
			ORDER BY active_at
			LIMIT $3
			FOR UPDATE SKIP LOCKED
		), claimed AS (
			UPDATE borrow_requests br
			SET return_reminder_sent_at = now()
			FROM due
			WHERE br.id = due.id
			RETURNING br.id, br.book_id, br.requester_id, br.active_at
		)
		SELECT c.id, c.requester_id, b.title, c.active_at
		FROM claimed c
		JOIN books b ON b.id = c.book_id
	`, StatusActive, after.Seconds(), limit)
	if err != nil {
		return nil, fmt.Errorf("claiming due reminders: %w", err)
	}
	defer rows.Close()

	var out []DueReminder
	for rows.Next() {
		var d DueReminder
		if err := rows.Scan(&d.RequestID, &d.BorrowerID, &d.BookTitle, &d.ActiveAt); err != nil {
			return nil, fmt.Errorf("scanning due reminder: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ReleaseReminder undoes a claim so a failed send is retried on the next check.
func (s *Store) ReleaseReminder(ctx context.Context, requestID int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE borrow_requests SET return_reminder_sent_at = NULL WHERE id = $1`, requestID)
	if err != nil {
		return fmt.Errorf("releasing reminder claim: %w", err)
	}
	return nil
}

type reminderStore interface {
	ClaimDueReminders(ctx context.Context, after time.Duration, limit int) ([]DueReminder, error)
	ReleaseReminder(ctx context.Context, requestID int) error
}

type ReminderWorker struct {
	store    reminderStore
	notifier Notifier
	logger   *slog.Logger
	after    time.Duration
	interval time.Duration
}

func NewReminderWorker(store reminderStore, notifier Notifier, logger *slog.Logger) *ReminderWorker {
	return &ReminderWorker{
		store: store, notifier: notifier, logger: logger,
		after: ReturnReminderAfter, interval: reminderCheckInterval,
	}
}

// Run blocks until ctx is cancelled. It checks once at startup, then on every tick.
func (w *ReminderWorker) Run(ctx context.Context) {
	w.sendDue(ctx)
	t := time.NewTicker(w.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.sendDue(ctx)
		}
	}
}

func (w *ReminderWorker) sendDue(ctx context.Context) {
	due, err := w.store.ClaimDueReminders(ctx, w.after, reminderBatchSize)
	if err != nil {
		w.logger.Error("claiming return reminders failed", "error", err)
		return
	}
	for _, d := range due {
		daysOut := int(time.Since(d.ActiveAt).Hours() / 24)

		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := w.notifier.NotifyReturnReminder(sendCtx, d.BorrowerID, d.BookTitle, daysOut, d.RequestID)
		cancel()

		if err != nil {
			w.logger.Error("return reminder failed, will retry", "error", err, "request_id", d.RequestID)
			// WithoutCancel: still release the claim if we're shutting down.
			if relErr := w.store.ReleaseReminder(context.WithoutCancel(ctx), d.RequestID); relErr != nil {
				w.logger.Error("failed to release reminder claim", "error", relErr, "request_id", d.RequestID)
			}
			continue
		}
		w.logger.Info("return reminder sent", "request_id", d.RequestID, "borrower_id", d.BorrowerID)
	}
}
