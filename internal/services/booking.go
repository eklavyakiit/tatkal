package services

import (
	"context"
	"errors"
	"strings"

	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

type BookingService struct{ store storage.Store }

func NewBookingService(store storage.Store) *BookingService {
	return &BookingService{store: store}
}

func (s *BookingService) GetAllBookings(ctx context.Context) ([]models.Booking, error) {
	return s.store.GetAllBookings(ctx)
}

func (s *BookingService) GetBooking(ctx context.Context, id int) (models.Booking, bool, error) {
	return s.store.GetBooking(ctx, id)
}

func (s *BookingService) CancelBooking(ctx context.Context, id int) (models.Booking, bool, error) {
	return s.store.CancelBooking(ctx, id)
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

func (s *BookingService) CreateBooking(ctx context.Context, req models.BookingRequest) (models.Booking, error) {
	//create a new booking
	booking := models.Booking{

		PassengerName: req.PassengerName,
		TrainNumber:   req.TrainNumber,
		Source:        req.Source,
		Destination:   req.Destination,
		Class:         req.Class,
		Status:        models.BookingConfirmed,
	}
	return s.store.CreateBooking(ctx, booking)
}
