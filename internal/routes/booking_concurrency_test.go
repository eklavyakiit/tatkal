package routes_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/eklavyakiit/tatkal/internal/handlers"
	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/routes"
	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

func TestConcurrentBookingsDoNotOversell(t *testing.T) {
	store := storage.NewMemoryStore()
	router := routes.NewRouter(
		handlers.NewTrainHandler(services.NewTrainService(store)),
		handlers.NewBookingHandler(services.NewBookingService(store)),
	)

	checkConcurrentLifecycle(t, router, router)
}

func checkConcurrentLifecycle(t *testing.T, router, secondRouter http.Handler) {
	t.Helper()
	const (
		passengers   = 100
		initialSeats = 5
		bookingsPath = "/api/v1/bookings"
		trainPath    = "/api/v1/trains/12801"
	)

	checkSeats := func(want int) {
		t.Helper()
		train := decode[models.Train](t,
			request(t, router, http.MethodGet, trainPath, "", http.StatusOK))
		if got := train.Seats["SL"]; got != want {
			t.Fatalf("got %d available sleeper seats, want %d", got, want)
		}
	}
	checkSeats(initialSeats)

	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, passengers)
	for passenger := 1; passenger <= passengers; passenger++ {
		go func(passenger int) {
			body := fmt.Sprintf(`{"passenger_name":"Passenger %d","train_number":"12801","source":"Delhi","destination":"Patna","class":"SL"}`, passenger)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, bookingsPath, strings.NewReader(body))
			response := httptest.NewRecorder()

			<-start
			target := router
			if passenger%2 == 0 {
				target = secondRouter
			}
			target.ServeHTTP(response, req)
			responses <- response
		}(passenger)
	}
	close(start)

	successfulIDs := make(map[int]bool)
	conflicts := 0
	for range passengers {
		response := <-responses
		switch response.Code {
		case http.StatusCreated:
			booking := decode[models.BookingResponse](t, response)
			if booking.BookingID <= 0 || successfulIDs[booking.BookingID] || booking.Status != models.BookingConfirmed {
				t.Fatalf("unexpected successful booking: %+v", booking)
			}
			successfulIDs[booking.BookingID] = true
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected booking response %d: %s", response.Code, response.Body)
		}
	}

	if len(successfulIDs) != initialSeats || conflicts != passengers-initialSeats {
		t.Fatalf("got %d bookings and %d conflicts, want %d and %d",
			len(successfulIDs), conflicts, initialSeats, passengers-initialSeats)
	}

	bookings := decode[[]models.Booking](t,
		request(t, router, http.MethodGet, bookingsPath, "", http.StatusOK))
	if len(bookings) != initialSeats {
		t.Fatalf("got %d stored bookings, want %d", len(bookings), initialSeats)
	}
	for _, booking := range bookings {
		if !successfulIDs[booking.ID] || booking.Status != models.BookingConfirmed {
			t.Fatalf("unexpected stored booking: %+v", booking)
		}
		delete(successfulIDs, booking.ID)
	}
	checkSeats(0)

	cancelPath := bookingsPath + "/" + strconv.Itoa(bookings[0].ID)
	cancelStart := make(chan struct{})
	cancellations := make(chan *httptest.ResponseRecorder, 20)
	for i := range cap(cancellations) {
		target := router
		if i%2 == 0 {
			target = secondRouter
		}
		go func() {
			response := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, cancelPath, nil)
			<-cancelStart
			target.ServeHTTP(response, req)
			cancellations <- response
		}()
	}
	close(cancelStart)
	for range cap(cancellations) {
		response := <-cancellations
		if response.Code != http.StatusOK {
			t.Fatalf("unexpected cancellation response %d: %s", response.Code, response.Body)
		}
		booking := decode[models.Booking](t, response)
		if booking.ID != bookings[0].ID || booking.Status != models.BookingCancelled {
			t.Fatalf("unexpected cancelled booking: %+v", booking)
		}
	}
	checkSeats(1)

	replacement := `{"passenger_name":"Replacement Passenger","train_number":"12801","source":"Delhi","destination":"Patna","class":"SL"}`
	request(t, router, http.MethodPost, bookingsPath, replacement, http.StatusCreated)
	request(t, secondRouter, http.MethodPost, bookingsPath, replacement, http.StatusConflict)
	checkSeats(0)
}
