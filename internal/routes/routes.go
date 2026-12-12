package routes

import (
	"net/http"

	"github.com/eklavyakiit/tatkal/internal/handlers"
)

func NewRouter(booking *handlers.BookingHandler) *http.ServeMux {
	mux := http.NewServeMux()
	//register get endpoints
	mux.HandleFunc("GET /{$}", handlers.HomeHandler)
	mux.HandleFunc("GET /health", handlers.HealthHandler)
	mux.HandleFunc("GET /api/v1/trains", handlers.TrainsHandler)
	mux.HandleFunc("GET /api/v1/trains/{id}", handlers.TrainDetailsHandler)

	//register post endpoints
	mux.HandleFunc("POST /api/v1/bookings", booking.Create)
	return mux
}
