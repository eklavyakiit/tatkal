package storage

import (
	"context"
	"errors"

	"github.com/eklavyakiit/tatkal/internal/models"
)

// shared storage operations for train and booking services
type Store interface {
	CreateBooking(context.Context, models.Booking) (models.Booking, error)
	CancelBooking(context.Context, int) (models.Booking, bool, error)
	GetBooking(context.Context, int) (models.Booking, bool, error)
	GetAllBookings(context.Context) ([]models.Booking, error)
	GetTrain(context.Context, string) (models.Train, bool, error)
	GetAllTrains(context.Context) ([]models.Train, error)
	Ping(context.Context) error
	CreateAccount(context.Context, models.Account) (models.Account, error)
	FindAccount(context.Context, string) (models.Account, error)
	Search(context.Context, models.Search) ([]models.Departure, error)
	CreateHold(context.Context, int64, models.HoldRequest, models.HoldPolicy, models.Retry) (models.Hold, error)
	GetHold(context.Context, int64, int64) (models.Hold, error)
	ReleaseHold(context.Context, int64, int64) (models.Hold, error)
	ConfirmHold(context.Context, int64, int64, models.Retry) (models.Booking, error)
	ExpireHolds(context.Context, int) error
	ListOwnedBookings(context.Context, int64) ([]models.Booking, error)
	GetOwnedBooking(context.Context, int64, int) (models.Booking, error)
	CancelOwnedBooking(context.Context, int64, int) (models.Booking, error)
}

var (
	ErrNotFound    = errors.New("record not found")
	ErrEmailTaken  = errors.New("email already registered")
	ErrKeyConflict = errors.New("idempotency key was used with different input")
	ErrWindow      = errors.New("Tatkal booking window is closed")
	ErrExpired     = errors.New("hold has expired")
	ErrHoldState   = errors.New("operation conflicts with hold state")
)
