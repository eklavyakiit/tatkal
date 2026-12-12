package storage

import (
	"errors"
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
	trains map[string]models.Train
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		bookings: make(map[int]models.Booking),
		// starting booking id
		nextBookingID: 1001,
		trains: map[string]models.Train{
			"12801": {TrainNumber: "12801", TrainName: "Purushottam Express", Seats: map[string]int{"SL": 5, "3A": 3, "2A": 2}},
			"12802": {TrainNumber: "12802", TrainName: "Purushottam Express", Seats: map[string]int{"SL": 10, "3A": 5, "2A": 3}},
		},
	}
}

// function to create and store a booking
func (s *MemoryStore) CreateBooking(booking models.Booking) (models.Booking, error) {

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

	//store the booking in the map
	s.bookings[s.nextBookingID] = booking

	//increment the booking id for the next booking
	s.nextBookingID++

	//return the newly created booking
	return booking, nil
}

func (s *MemoryStore) GetBooking(id int) (models.Booking, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	booking, exists := s.bookings[id]
	return booking, exists
}
