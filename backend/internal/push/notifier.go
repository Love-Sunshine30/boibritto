package push

import (
	"context"
	"fmt"
)

type RequestNotifier struct{ sender Sender }

func NewRequestNotifier(sender Sender) *RequestNotifier { return &RequestNotifier{sender: sender} }

func requestData(kind string, requestID int, status string) map[string]string {
	d := map[string]string{"type": kind, "request_id": fmt.Sprintf("%d", requestID)}
	if status != "" {
		d["status"] = status
	}
	return d
}

func displayName(name string) string {
	if name == "" {
		return "Someone"
	}
	return name
}

// Owner: someone asked to borrow their book.
func (n *RequestNotifier) NotifyNewRequest(ctx context.Context, ownerID int, requesterName, bookTitle string, requestID int) error {
	return n.sender.Send(ctx, ownerID, Payload{
		Title: "New borrow request",
		Body:  fmt.Sprintf("%s wants to borrow \"%s\"", displayName(requesterName), bookTitle),
		Data:  requestData("new_request", requestID, "pending"),
	})
}

// Requester: the owner accepted or declined.
func (n *RequestNotifier) NotifyRequestDecision(ctx context.Context, requesterID int, bookTitle string, accepted bool, requestID int) error {
	title := "Request declined"
	body := fmt.Sprintf("Your request for \"%s\" was declined.", bookTitle)
	status := "rejected"
	if accepted {
		title = "Request accepted"
		body = fmt.Sprintf("Your request for \"%s\" was accepted. Message the owner to arrange the handoff.", bookTitle)
		status = "accepted"
	}
	return n.sender.Send(ctx, requesterID, Payload{Title: title, Body: body, Data: requestData("request_update", requestID, status)})
}

// The other party already confirmed the physical handoff.
func (n *RequestNotifier) NotifyHandoffConfirmationNeeded(ctx context.Context, recipientUserID, requestID int) error {
	return n.sender.Send(ctx, recipientUserID, Payload{
		Title: "Confirm book handoff",
		Body:  "The other party confirmed the exchange. Please confirm on your end too.",
		Data:  requestData("handoff_confirmation_needed", requestID, "accepted"),
	})
}

// The party who confirmed first: the second confirmation just made it active.
func (n *RequestNotifier) NotifyHandoffComplete(ctx context.Context, recipientUserID int, bookTitle string, requestID int) error {
	return n.sender.Send(ctx, recipientUserID, Payload{
		Title: "Handoff confirmed",
		Body:  fmt.Sprintf("Both of you confirmed. \"%s\" is now on loan.", bookTitle),
		Data:  requestData("request_update", requestID, "active"),
	})
}

// Borrower: the owner marked the book returned.
func (n *RequestNotifier) NotifyReturned(ctx context.Context, borrowerID int, bookTitle string, requestID int) error {
	return n.sender.Send(ctx, borrowerID, Payload{
		Title: "Book returned",
		Body:  fmt.Sprintf("\"%s\" was marked as returned.", bookTitle),
		Data:  requestData("request_update", requestID, "returned"),
	})
}

// NotifyReturnReminder nudges a borrower who has had a book for a while.
func (n *RequestNotifier) NotifyReturnReminder(ctx context.Context, borrowerID int, bookTitle string, daysOut, requestID int) error {
	return n.sender.Send(ctx, borrowerID, Payload{
		Title: "Time to return your book?",
		Body:  fmt.Sprintf("You've had \"%s\" for %d days. Arrange to return it to the owner.", bookTitle, daysOut),
		Data:  requestData("request_update", requestID, "active"),
	})
}
