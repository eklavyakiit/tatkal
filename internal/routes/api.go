package routes

import (
	"context"
	"net/http"
	"time"

	"github.com/eklavyakiit/tatkal/internal/handlers"
	"github.com/eklavyakiit/tatkal/internal/storage"
	"github.com/eklavyakiit/tatkal/internal/utils"
)

func NewAPIRouter(train *handlers.TrainHandler, legacy *handlers.BookingHandler, api *handlers.API, store storage.Store, compatibility bool) http.Handler {
	mux := newPublicRouter(train)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) {
		utils.WriteJSON(w, http.StatusOK, map[string]string{"status": "live"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := store.Ping(ctx); err != nil {
			utils.WriteError(w, http.StatusServiceUnavailable, "storage unavailable")
			return
		}
		utils.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("POST /api/v1/auth/register", api.Register)
	mux.HandleFunc("POST /api/v1/auth/login", api.Login)
	mux.HandleFunc("POST /api/v1/holds", api.RequireAuth(api.CreateHold))
	mux.HandleFunc("GET /api/v1/holds/{id}", api.RequireAuth(api.GetHold))
	mux.HandleFunc("DELETE /api/v1/holds/{id}", api.RequireAuth(api.ReleaseHold))
	mux.HandleFunc("POST /api/v1/holds/{id}/confirm", api.RequireAuth(api.ConfirmHold))

	withCompatibility := func(secure, local http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if compatibility && len(r.Header.Values("Authorization")) == 0 {
				local(w, r)
				return
			}
			secure(w, r)
		}
	}
	for _, prefix := range prefixes {
		mux.HandleFunc("GET "+prefix+"/trains/search", api.Search)
		mux.HandleFunc("GET "+prefix+"/bookings", withCompatibility(api.RequireAuth(api.ListBookings), legacy.List))
		mux.HandleFunc("GET "+prefix+"/bookings/{id}", withCompatibility(api.RequireAuth(api.GetBooking), legacy.Details))
		mux.HandleFunc("DELETE "+prefix+"/bookings/{id}", withCompatibility(api.RequireAuth(api.CancelBooking), legacy.Cancel))
		mux.HandleFunc("POST "+prefix+"/bookings", withCompatibility(api.RequireAuth(api.DirectBookingDisabled), legacy.Create))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		if pattern == "" {
			mux.ServeHTTP(routeErrorWriter{w}, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

type routeErrorWriter struct{ http.ResponseWriter }

func (w routeErrorWriter) WriteHeader(status int) {
	utils.WriteError(w.ResponseWriter, status, http.StatusText(status))
}

func (w routeErrorWriter) Write(data []byte) (int, error) { return len(data), nil }
