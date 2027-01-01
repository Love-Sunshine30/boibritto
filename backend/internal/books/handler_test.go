package books

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestList_PassesAvailableFilter(t *testing.T) {
	var got ListBooksFilter
	store := &fakeStore{listFn: func(ctx context.Context, f ListBooksFilter) ([]Book, error) {
		got = f
		return nil, nil
	}}
	h := &handler{svc: NewService(store, &fakeProfileChecker{complete: true})}

	rec := httptest.NewRecorder()
	h.list(rec, httptest.NewRequest(http.MethodGet, "/books?available=true", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !got.AvailableOnly {
		t.Error("AvailableOnly was not passed through to the store")
	}
}

func TestList_RejectsInvalidAvailableValue(t *testing.T) {
	h := &handler{svc: NewService(&fakeStore{}, &fakeProfileChecker{complete: true})}

	rec := httptest.NewRecorder()
	h.list(rec, httptest.NewRequest(http.MethodGet, "/books?available=maybe", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
