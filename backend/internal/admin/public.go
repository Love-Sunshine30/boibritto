package admin

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"boibritto/internal/apihttp"
	"boibritto/internal/app"
	"boibritto/internal/books"
)

// MountPublic registers the unauthenticated stats route for the landing page.
// It must be mounted on the root router, outside the /api/v1 RequireAuth group.
// It lives in this package because it shares the admin stats query.
func MountPublic(r chi.Router, a *app.App) {
	svc := NewService(books.NewStore(a.DB), NewStore(a.DB))

	r.Get("/public/stats", func(w http.ResponseWriter, r *http.Request) {
		resp, err := svc.GetPublicStats(r.Context())
		if err != nil {
			apihttp.RespondError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=60")
		apihttp.RespondJSON(w, http.StatusOK, resp)
	})
}
