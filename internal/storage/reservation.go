package storage

import (
	"time"

	"github.com/eklavyakiit/tatkal/internal/models"
)

func holdDeadline(now time.Time, policy models.HoldPolicy) (time.Time, error) {
	if now.Before(policy.OpensAt) || !now.Before(policy.ClosesAt) {
		return time.Time{}, ErrWindow
	}
	deadline := now.Add(policy.Duration)
	if policy.ClosesAt.Before(deadline) {
		deadline = policy.ClosesAt
	}
	return deadline.UTC().Truncate(time.Microsecond), nil
}

func makeHold(req models.HoldRequest, deadline time.Time) models.Hold {
	return models.Hold{
		PassengerName: req.PassengerName, TrainNumber: req.TrainNumber, Source: req.Source,
		Destination: req.Destination, TravelDate: req.TravelDate, Class: req.Class,
		Status: models.HoldActive, ExpiresAt: deadline,
	}
}

func bookingFromHold(owner int64, hold models.Hold) models.Booking {
	return models.Booking{
		OwnerID: owner, PassengerName: hold.PassengerName, TrainNumber: hold.TrainNumber,
		Source: hold.Source, Destination: hold.Destination, TravelDate: hold.TravelDate,
		Class: hold.Class, Status: models.BookingConfirmed,
	}
}
