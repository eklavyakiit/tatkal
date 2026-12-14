package routes

import (
	"net/http"

	"github.com/eklavyakiit/tatkal/internal/handlers"
)

var prefixes = []string{"", "/api/v1"}

func newPublicRouter(train *handlers.TrainHandler) *http.ServeMux {
	mux := http.NewServeMux()
	//register get endpoints
	mux.HandleFunc("GET /{$}", handlers.HomeHandler)
	mux.HandleFunc("GET /health", handlers.HealthHandler)
	for _, prefix := range prefixes {
		mux.HandleFunc("GET "+prefix+"/trains", train.List)
		mux.HandleFunc("GET "+prefix+"/trains/{id}", train.Details)
	}
	return mux
}

// build the legacy exercise router for in-process callers
func NewRouter(train *handlers.TrainHandler, booking *handlers.BookingHandler) *http.ServeMux {
	mux := newPublicRouter(train)
	for _, prefix := range prefixes {
		mux.HandleFunc("GET "+prefix+"/bookings", booking.List)
		mux.HandleFunc("GET "+prefix+"/bookings/{id}", booking.Details)

		mux.HandleFunc("DELETE "+prefix+"/bookings/{id}", booking.Cancel)

		//register post endpoints
		mux.HandleFunc("POST "+prefix+"/bookings", booking.Create)
	}
	return mux
}
