package routes_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eklavyakiit/tatkal/internal/handlers"
	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/routes"
	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

func request(t *testing.T, router http.Handler, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body)))
	if response.Code != status {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, response.Code, status, response.Body)
	}
	return response
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var data T
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestBookingAndTrainReads(t *testing.T) {
	for _, prefix := range []string{"", "/api/v1"} {
		t.Run(prefix+"/bookings", func(t *testing.T) {
			store := storage.NewMemoryStore()
			router := routes.NewRouter(
				handlers.NewTrainHandler(services.NewTrainService(store)),
				handlers.NewBookingHandler(services.NewBookingService(store)),
			)
			trainsPath := prefix + "/trains"
			bookingsPath := prefix + "/bookings"

			trains := decode[[]models.Train](t, request(t, router, "GET", trainsPath, "", 200))
			if len(trains) != 2 || trains[0].TrainNumber != "12801" || trains[1].TrainNumber != "12802" || trains[0].Seats["SL"] != 5 {
				t.Fatalf("unexpected train list: %+v", trains)
			}
			train := decode[models.Train](t, request(t, router, "GET", trainsPath+"/12801", "", 200))
			if train.TrainNumber != "12801" || train.Seats["SL"] != 5 {
				t.Fatalf("unexpected train: %+v", train)
			}
			request(t, router, "GET", trainsPath+"/99999", "", 404)
			request(t, router, "GET", trainsPath+"/%20", "", 400)

			bookings := decode[[]models.Booking](t, request(t, router, "GET", bookingsPath, "", 200))
			if bookings == nil || len(bookings) != 0 {
				t.Fatalf("expected an empty array, got %#v", bookings)
			}
			for _, id := range []string{"abc", "0", "-1", "99999999999999999999999999"} {
				request(t, router, "GET", bookingsPath+"/"+id, "", 400)
			}
			request(t, router, "GET", bookingsPath+"/99999", "", 404)
			for _, path := range []string{trainsPath, trainsPath + "/12801", bookingsPath} {
				request(t, router, "DELETE", path, "", 405)
			}

			body := `{"passenger_name":"Asha","train_number":"12801","source":"Delhi","destination":"Patna","class":"SL"}`
			created := decode[models.BookingResponse](t, request(t, router, "POST", bookingsPath, body, 201))
			if created.BookingID != 1001 || created.Status != "CONFIRMED" {
				t.Fatalf("unexpected POST response: %+v", created)
			}
			request(t, router, "POST", bookingsPath, body, 201)

			bookings = decode[[]models.Booking](t, request(t, router, "GET", bookingsPath, "", 200))
			if len(bookings) != 2 || bookings[0].ID != 1001 || bookings[1].ID != 1002 {
				t.Fatalf("unexpected booking list: %+v", bookings)
			}
			booking := decode[models.Booking](t, request(t, router, "GET", bookingsPath+"/1001", "", 200))
			if booking != bookings[0] || booking.PassengerName != "Asha" {
				t.Fatalf("unexpected booking: %+v", booking)
			}
			train = decode[models.Train](t, request(t, router, "GET", trainsPath+"/12801", "", 200))
			trains = decode[[]models.Train](t, request(t, router, "GET", trainsPath, "", 200))
			if train.Seats["SL"] != 3 || len(trains) != 2 || trains[0].Seats["SL"] != 3 || trains[1].Seats["SL"] != 10 {
				t.Fatalf("unexpected updated inventory: %+v, %+v", train, trains)
			}
		})
	}
}

func TestConcurrentCancellation(t *testing.T) {
	for _, prefix := range []string{"", "/api/v1"} {
		t.Run(prefix+"/bookings", func(t *testing.T) {
			store := storage.NewMemoryStore()
			router := routes.NewRouter(
				handlers.NewTrainHandler(services.NewTrainService(store)),
				handlers.NewBookingHandler(services.NewBookingService(store)),
			)
			bookingPath := prefix + "/bookings/1001"
			request(t, router, "DELETE", bookingPath, "", 404)
			request(t, router, "DELETE", prefix+"/bookings/0", "", 400)
			body := `{"passenger_name":"Asha","train_number":"12801","source":"Delhi","destination":"Patna","class":"SL"}`
			request(t, router, "POST", prefix+"/bookings", body, 201)

			start := make(chan struct{})
			responses := make(chan *httptest.ResponseRecorder, 16)
			for range cap(responses) {
				go func() {
					<-start
					response := httptest.NewRecorder()
					router.ServeHTTP(response, httptest.NewRequest("DELETE", bookingPath, nil))
					responses <- response
				}()
			}
			close(start)
			for range cap(responses) {
				response := <-responses
				if response.Code != http.StatusOK {
					t.Fatalf("DELETE returned %d: %s", response.Code, response.Body)
				}
				booking := decode[models.Booking](t, response)
				if booking.ID != 1001 || booking.Status != models.BookingCancelled {
					t.Fatalf("unexpected cancellation response: %+v", booking)
				}
			}

			booking := decode[models.Booking](t, request(t, router, "GET", bookingPath, "", 200))
			if booking.Status != models.BookingCancelled {
				t.Fatalf("unexpected booking status: %s", booking.Status)
			}
			bookings := decode[[]models.Booking](t, request(t, router, "GET", prefix+"/bookings", "", 200))
			if len(bookings) != 1 || bookings[0] != booking {
				t.Fatalf("expected cancelled booking in list: %+v", bookings)
			}
			train := decode[models.Train](t, request(t, router, "GET", prefix+"/trains/12801", "", 200))
			if train.Seats["SL"] != 5 {
				t.Fatalf("expected exactly one restored seat, got %d available", train.Seats["SL"])
			}
		})
	}
}
