package models

import (
	"time"
	_ "time/tzdata"
)

var Kolkata = func() *time.Location {
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	return location
}()

const DateLayout = "2006-01-02"

const (
	HoldActive    = "HELD"
	HoldConfirmed = "CONFIRMED"
	HoldReleased  = "RELEASED"
	HoldExpired   = "EXPIRED"
)

type Account struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
}

type Search struct {
	Source      string
	Destination string
	TravelDate  string
	Class       string
}

type InventoryKey struct {
	TrainNumber string
	TravelDate  string
	Class       string
}

type Departure struct {
	TrainNumber    string    `json:"train_number"`
	TrainName      string    `json:"train_name"`
	Source         string    `json:"source"`
	Destination    string    `json:"destination"`
	TravelDate     string    `json:"travel_date"`
	Class          string    `json:"class"`
	Capacity       int       `json:"capacity"`
	AvailableSeats int       `json:"available_seats"`
	OpensAt        time.Time `json:"opens_at"`
	ClosesAt       time.Time `json:"closes_at"`
	BookingOpen    bool      `json:"booking_open"`
}

type HoldRequest struct {
	BookingRequest
	TravelDate string `json:"travel_date"`
}

type Hold struct {
	ID            int64     `json:"id"`
	PassengerName string    `json:"passenger_name"`
	TrainNumber   string    `json:"train_number"`
	Source        string    `json:"source"`
	Destination   string    `json:"destination"`
	TravelDate    string    `json:"travel_date"`
	Class         string    `json:"class"`
	Status        string    `json:"status"`
	ExpiresAt     time.Time `json:"expires_at"`
	BookingID     int       `json:"booking_id,omitempty"`
}

func (h Hold) InventoryKey() InventoryKey {
	return InventoryKey{h.TrainNumber, h.TravelDate, h.Class}
}

type HoldPolicy struct {
	OpensAt  time.Time
	ClosesAt time.Time
	Duration time.Duration
}

type Retry struct {
	Key         string
	Fingerprint string
}
