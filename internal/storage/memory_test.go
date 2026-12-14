package storage_test

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

func TestSnapshotsAreIndependent(t *testing.T) {
	store := storage.NewMemoryStore()
	train, _, _ := store.GetTrain(t.Context(), "12801")
	trains, _ := store.GetAllTrains(t.Context())
	req := models.Booking{TrainNumber: "12801", Class: "SL"}
	if _, err := store.CreateBooking(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if train.Seats["SL"] != 5 || trains[0].Seats["SL"] != 5 {
		t.Fatal("a booking changed an earlier train snapshot")
	}
	train.Seats["SL"] = 99
	if trains[0].Seats["SL"] != 5 {
		t.Fatal("train snapshots share a map")
	}
	delete(trains[0].Seats, "SL")
	current, _, _ := store.GetTrain(t.Context(), "12801")
	if current.Seats["SL"] != 4 {
		t.Fatalf("snapshot changes leaked into inventory: %+v", current)
	}
	bookings, _ := store.GetAllBookings(t.Context())
	bookings[0].Class = "2A"
	booking, _, _ := store.GetBooking(t.Context(), 1001)
	if booking.Class != "SL" {
		t.Fatalf("snapshot changes leaked into bookings: %+v", booking)
	}
	var empty storage.MemoryStore
	if trains, _ := empty.GetAllTrains(t.Context()); trains == nil || len(trains) != 0 {
		t.Fatalf("expected a non-nil empty train slice, got %#v", trains)
	}
}

func TestConcurrentReadsAndBookings(t *testing.T) {
	store := storage.NewMemoryStore()
	const attempts = 30
	start := make(chan struct{})
	results := make(chan error, attempts)
	var workers sync.WaitGroup

	for range attempts {
		workers.Go(func() {
			<-start
			_, err := store.CreateBooking(t.Context(), models.Booking{TrainNumber: "12801", Class: "SL"})
			results <- err
		})
	}
	for range 4 {
		workers.Go(func() {
			<-start
			for range 100 {
				train, exists, _ := store.GetTrain(t.Context(), "12801")
				trains, _ := store.GetAllTrains(t.Context())
				if !exists || train.Seats["SL"] < 0 || train.Seats["SL"] > 5 ||
					len(trains) != 2 || trains[0].Seats["SL"] < 0 || trains[0].Seats["SL"] > 5 {
					t.Errorf("unexpected concurrent inventory: %+v, %+v", train, trains)
					return
				}
				if _, err := json.Marshal(trains); err != nil {
					t.Error(err)
					return
				}
				bookings, _ := store.GetAllBookings(t.Context())
				for i, booking := range bookings {
					if booking.ID != 1001+i {
						t.Errorf("unexpected concurrent booking ID: %d", booking.ID)
						return
					}
				}
			}
		})
	}
	close(start)
	workers.Wait()
	close(results)

	successes := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case !errors.Is(err, storage.ErrNoSeats):
			t.Errorf("unexpected booking error: %v", err)
		}
	}
	train, _, _ := store.GetTrain(t.Context(), "12801")
	if bookings, _ := store.GetAllBookings(t.Context()); successes != 5 || len(bookings) != 5 || train.Seats["SL"] != 0 {
		t.Fatalf("got %d successful requests, %d stored bookings and %d seats remaining", successes, len(bookings), train.Seats["SL"])
	}
}
