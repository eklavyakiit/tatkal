package storage

import (
	"context"
	"errors"
	"maps"
	"sort"
	"sync"

	"github.com/eklavyakiit/tatkal/internal/models"
)

// errors related to booking
var (
	ErrTrainNotFound = errors.New("train not found")
	ErrInvalidClass  = errors.New("invalid train class")
	ErrNoSeats       = errors.New("no seats available")
)

type MemoryStore struct {
	// mutex to protect shared data
	mu sync.RWMutex
	// data structure for in memory storage (map)
	bookings      map[int]models.Booking
	nextBookingID int
	// in memory storage for trains and available seats
	trains       map[string]models.Train
	reservations memoryReservations
}

var _ Store = (*MemoryStore)(nil)

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		bookings: make(map[int]models.Booking),
		// starting booking id
		nextBookingID: 1001,
		reservations:  newMemoryReservations(),
		trains: map[string]models.Train{
			"12801": {TrainNumber: "12801", TrainName: "Purushottam Express", Seats: map[string]int{"SL": 5, "3A": 3, "2A": 2}},
			"12802": {TrainNumber: "12802", TrainName: "Purushottam Express", Seats: map[string]int{"SL": 10, "3A": 5, "2A": 3}},
		},
	}
}

// function to create and store a booking
func (s *MemoryStore) CreateBooking(_ context.Context, booking models.Booking) (models.Booking, error) {

	//lock the shared booking and train data
	s.mu.Lock()
	defer s.mu.Unlock()

	//check whether the train exists
	train, exists := s.trains[booking.TrainNumber]
	if !exists {
		return models.Booking{}, ErrTrainNotFound
	}

	//check whether the requested class exists
	availableSeats, exists := train.Seats[booking.Class]
	if !exists {
		return models.Booking{}, ErrInvalidClass
	}

	//check whether seats are available
	if availableSeats <= 0 {
		return models.Booking{}, ErrNoSeats
	}

	//decrement the available seat count
	train.Seats[booking.Class]--

	booking.ID = s.nextBookingID
	booking.Status = models.BookingConfirmed
	booking.OwnerID = 0
	booking.TravelDate = ""

	//store the booking in the map
	s.bookings[s.nextBookingID] = booking

	//increment the booking id for the next booking
	s.nextBookingID++

	//return the newly created booking
	return booking, nil
}

// CancelBooking restores a seat only on the first cancellation.
func (s *MemoryStore) CancelBooking(_ context.Context, id int) (models.Booking, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	booking, exists := s.bookings[id]
	if !exists || booking.OwnerID != 0 {
		return models.Booking{}, false, nil
	}
	if booking.Status == models.BookingCancelled {
		return booking, true, nil
	}

	// restore the seat and update the booking under the same lock
	s.trains[booking.TrainNumber].Seats[booking.Class]++
	booking.Status = models.BookingCancelled
	s.bookings[id] = booking
	return booking, true, nil
}

func (s *MemoryStore) GetBooking(_ context.Context, id int) (models.Booking, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	booking, exists := s.bookings[id]
	if booking.OwnerID != 0 {
		return models.Booking{}, false, nil
	}
	return booking, exists, nil
}

func (s *MemoryStore) GetAllBookings(_ context.Context) ([]models.Booking, error) {
	s.mu.RLock()
	bookings := make([]models.Booking, 0, len(s.bookings))
	for _, booking := range s.bookings {
		if booking.OwnerID == 0 {
			bookings = append(bookings, booking)
		}
	}
	s.mu.RUnlock()

	sort.Slice(bookings, func(i, j int) bool {
		return bookings[i].ID < bookings[j].ID
	})
	return bookings, nil
}

func (s *MemoryStore) GetAllTrains(_ context.Context) ([]models.Train, error) {
	s.mu.RLock()
	trains := make([]models.Train, 0, len(s.trains))
	for _, train := range s.trains {
		// copy the seats while holding the read lock
		train.Seats = maps.Clone(train.Seats)
		trains = append(trains, train)
	}
	s.mu.RUnlock()

	sort.Slice(trains, func(i, j int) bool {
		return trains[i].TrainNumber < trains[j].TrainNumber
	})
	return trains, nil
}

func (s *MemoryStore) GetTrain(_ context.Context, trainNumber string) (models.Train, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	train, exists := s.trains[trainNumber]
	train.Seats = maps.Clone(train.Seats)
	return train, exists, nil
}
