package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

type BookingService struct{ store *storage.MemoryStore }

func NewBookingService(store *storage.MemoryStore) *BookingService {
	return &BookingService{store: store}
}

// validate the incoming booking details
func ValidateBooking(booking models.BookingRequest) error {

	//check if passenger name is empty
	if strings.TrimSpace(booking.PassengerName) == "" {
		return errors.New("Passenger name is required")
	}

	//check if train number is empty
	if strings.TrimSpace(booking.TrainNumber) == "" {
		return errors.New("Train number is required")
	}

	//check if source and destination are provided
	if strings.TrimSpace(booking.Source) == "" {
		return errors.New("Source is required")
	}

	if strings.TrimSpace(booking.Destination) == "" {
		return errors.New("Destination is required")
	}

	//source and destination cannot be the same
	if strings.EqualFold(
		strings.TrimSpace(booking.Source),
		strings.TrimSpace(booking.Destination),
	) {
		return errors.New("Source and destination cannot be the same")
	}

	//check if the requested class is valid
	switch booking.Class {
	case "SL", "3A", "2A", "1A":
		return nil

	default:
		return errors.New("Invalid travel class")
	}
}

func (s *BookingService) CreateBooking(req models.BookingRequest) (models.Booking, error) {
	//print the received booking details
	fmt.Println("New Booking Request Received!")
	fmt.Println("Passenger:", req.PassengerName)
	fmt.Println("Train:", req.TrainNumber)
	fmt.Println("Source:", req.Source)
	fmt.Println("Destination:", req.Destination)
	fmt.Println("Class:", req.Class)

	//create a new booking
	booking := models.Booking{

		PassengerName: req.PassengerName,
		TrainNumber:   req.TrainNumber,
		Source:        req.Source,
		Destination:   req.Destination,
		Class:         req.Class,
		Status:        "CONFIRMED",
	}
	return s.store.CreateBooking(booking)
}
