package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

type ReservationService struct {
	store                storage.Store
	openHour, openMinute int
	holdDuration         time.Duration
}

func NewReservationService(store storage.Store, opening time.Time, holdDuration time.Duration) *ReservationService {
	return &ReservationService{store: store, openHour: opening.Hour(), openMinute: opening.Minute(), holdDuration: holdDuration}
}

func parseTravelDate(date string) (time.Time, error) {
	day, err := time.ParseInLocation(models.DateLayout, date, models.Kolkata)
	if err != nil || day.Year() < 1 || day.Format(models.DateLayout) != date {
		return time.Time{}, fmt.Errorf("%w: travel_date must be YYYY-MM-DD", ErrInvalidInput)
	}
	return day, nil
}

func normalizeStation(value string) string {
	return strings.ToUpper(strings.Join(strings.Fields(value), " "))
}

func validStations(source, destination string) bool {
	return source != "" && destination != "" && source != destination &&
		len(source) <= 80 && len(destination) <= 80 &&
		!strings.ContainsRune(source, 0) && !strings.ContainsRune(destination, 0)
}

func validClass(class string) bool {
	switch class {
	case "SL", "3A", "2A", "1A":
		return true
	}
	return false
}

func (s *ReservationService) policy(day time.Time) models.HoldPolicy {
	previous := day.AddDate(0, 0, -1)
	open := time.Date(previous.Year(), previous.Month(), previous.Day(), s.openHour, s.openMinute, 0, 0, models.Kolkata)
	return models.HoldPolicy{OpensAt: open, ClosesAt: day.AddDate(0, 0, 1), Duration: s.holdDuration}
}

func (s *ReservationService) Search(ctx context.Context, query models.Search) ([]models.Departure, error) {
	day, err := parseTravelDate(query.TravelDate)
	if err != nil {
		return nil, err
	}
	query.Source, query.Destination = normalizeStation(query.Source), normalizeStation(query.Destination)
	query.Class = strings.ToUpper(strings.TrimSpace(query.Class))
	if !validStations(query.Source, query.Destination) || (query.Class != "" && !validClass(query.Class)) {
		return nil, fmt.Errorf("%w: enter distinct stations and a valid class", ErrInvalidInput)
	}
	results, err := s.store.Search(ctx, query)
	if err != nil {
		return nil, err
	}
	now, policy := time.Now(), s.policy(day)
	for i := range results {
		results[i].OpensAt, results[i].ClosesAt = policy.OpensAt, policy.ClosesAt
		results[i].BookingOpen = !now.Before(policy.OpensAt) && now.Before(policy.ClosesAt)
	}
	return results, nil
}

func makeRetry(key string, input any) (models.Retry, error) {
	if key == "" {
		return models.Retry{}, nil
	}
	if len(key) > 128 || strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 || r == ',' }) >= 0 {
		return models.Retry{}, fmt.Errorf("%w: invalid Idempotency-Key", ErrInvalidInput)
	}
	data, err := json.Marshal(input)
	if err != nil {
		return models.Retry{}, err
	}
	return models.Retry{Key: key, Fingerprint: fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}

func (s *ReservationService) CreateHold(ctx context.Context, owner int64, req models.HoldRequest, key string) (models.Hold, error) {
	day, err := parseTravelDate(req.TravelDate)
	if err != nil {
		return models.Hold{}, err
	}
	req.Source, req.Destination = normalizeStation(req.Source), normalizeStation(req.Destination)
	req.Class = strings.ToUpper(strings.TrimSpace(req.Class))
	req.PassengerName = strings.TrimSpace(req.PassengerName)
	req.TrainNumber = strings.TrimSpace(req.TrainNumber)
	if !validStations(req.Source, req.Destination) || !validClass(req.Class) ||
		req.PassengerName == "" || len(req.PassengerName) > 120 || strings.ContainsRune(req.PassengerName, 0) ||
		req.TrainNumber == "" || len(req.TrainNumber) > 32 || strings.ContainsRune(req.TrainNumber, 0) {
		return models.Hold{}, fmt.Errorf("%w: enter a passenger, train number, valid stations and class", ErrInvalidInput)
	}
	retry, err := makeRetry(key, req)
	if err != nil {
		return models.Hold{}, err
	}
	return s.store.CreateHold(ctx, owner, req, s.policy(day), retry)
}

func (s *ReservationService) GetHold(ctx context.Context, owner, id int64) (models.Hold, error) {
	return s.store.GetHold(ctx, owner, id)
}

func (s *ReservationService) ReleaseHold(ctx context.Context, owner, id int64) (models.Hold, error) {
	return s.store.ReleaseHold(ctx, owner, id)
}

func (s *ReservationService) ConfirmHold(ctx context.Context, owner, id int64, key string) (models.Booking, error) {
	retry, err := makeRetry(key, id)
	if err != nil {
		return models.Booking{}, err
	}
	return s.store.ConfirmHold(ctx, owner, id, retry)
}

func (s *ReservationService) ListBookings(ctx context.Context, owner int64) ([]models.Booking, error) {
	return s.store.ListOwnedBookings(ctx, owner)
}

func (s *ReservationService) GetBooking(ctx context.Context, owner int64, id int) (models.Booking, error) {
	return s.store.GetOwnedBooking(ctx, owner, id)
}

func (s *ReservationService) CancelBooking(ctx context.Context, owner int64, id int) (models.Booking, error) {
	return s.store.CancelOwnedBooking(ctx, owner, id)
}
