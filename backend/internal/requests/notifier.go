package requests

import "context"

type Notifier interface {
	NotifyNewRequest(ctx context.Context, ownerID int, requesterName, bookTitle string, requestID int) error
	NotifyRequestDecision(ctx context.Context, requesterID int, bookTitle string, accepted bool, requestID int) error
	NotifyHandoffConfirmationNeeded(ctx context.Context, recipientUserID, requestID int) error
	NotifyHandoffComplete(ctx context.Context, recipientUserID int, bookTitle string, requestID int) error
	NotifyReturned(ctx context.Context, borrowerID int, bookTitle string, requestID int) error
	NotifyReturnReminder(ctx context.Context, borrowerID int, bookTitle string, daysOut, requestID int) error
}

type NoopNotifier struct{}

func (NoopNotifier) NotifyNewRequest(context.Context, int, string, string, int) error    { return nil }
func (NoopNotifier) NotifyRequestDecision(context.Context, int, string, bool, int) error { return nil }
func (NoopNotifier) NotifyHandoffConfirmationNeeded(context.Context, int, int) error     { return nil }
func (NoopNotifier) NotifyHandoffComplete(context.Context, int, string, int) error       { return nil }
func (NoopNotifier) NotifyReturned(context.Context, int, string, int) error              { return nil }
func (NoopNotifier) NotifyReturnReminder(context.Context, int, string, int, int) error   { return nil }
