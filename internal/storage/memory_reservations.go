package storage

import (
	"context"
	"sort"
	"time"

	"github.com/eklavyakiit/tatkal/internal/models"
)

type retryKey struct {
	owner          int64
	operation, key string
}

type memoryRetry struct {
	fingerprint string
	response    any
}

type memoryHold struct {
	owner int64
	hold  models.Hold
}

type memoryReservations struct {
	accounts   map[string]models.Account
	inventory  map[models.InventoryKey]models.Departure
	holds      map[int64]memoryHold
	active     map[models.InventoryKey]map[int64]struct{}
	retries    map[retryKey]memoryRetry
	nextHoldID int64
}

func newMemoryReservations() memoryReservations {
	r := memoryReservations{
		accounts:   make(map[string]models.Account),
		inventory:  make(map[models.InventoryKey]models.Departure),
		holds:      make(map[int64]memoryHold),
		active:     make(map[models.InventoryKey]map[int64]struct{}),
		retries:    make(map[retryKey]memoryRetry),
		nextHoldID: 1,
	}
	today := time.Now().In(models.Kolkata)
	for offset := range 14 {
		date := today.AddDate(0, 0, offset).Format(models.DateLayout)
		for _, train := range []struct {
			number, source, destination string
			seats                       map[string]int
		}{
			{"12801", "DELHI", "PATNA", map[string]int{"SL": 5, "3A": 3, "2A": 2}},
			{"12802", "PATNA", "DELHI", map[string]int{"SL": 10, "3A": 5, "2A": 3}},
		} {
			for class, capacity := range train.seats {
				key := models.InventoryKey{TrainNumber: train.number, TravelDate: date, Class: class}
				r.inventory[key] = models.Departure{
					TrainNumber: train.number, TrainName: "Purushottam Express",
					Source: train.source, Destination: train.destination, TravelDate: date,
					Class: class, Capacity: capacity, AvailableSeats: capacity,
				}
			}
		}
	}
	return r
}

func (s *MemoryStore) Ping(ctx context.Context) error { return ctx.Err() }

func (s *MemoryStore) CreateAccount(_ context.Context, account models.Account) (models.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.reservations.accounts[account.Email]; exists {
		return models.Account{}, ErrEmailTaken
	}
	account.ID = int64(len(s.reservations.accounts)) + 1
	s.reservations.accounts[account.Email] = account
	return account, nil
}

func (s *MemoryStore) FindAccount(_ context.Context, email string) (models.Account, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	account, exists := s.reservations.accounts[email]
	if !exists {
		return models.Account{}, ErrNotFound
	}
	return account, nil
}

func (s *MemoryStore) Search(_ context.Context, query models.Search) ([]models.Departure, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	results := make([]models.Departure, 0)
	now := time.Now()
	for key, row := range s.reservations.inventory {
		if row.Source != query.Source || row.Destination != query.Destination ||
			key.TravelDate != query.TravelDate || (query.Class != "" && key.Class != query.Class) {
			continue
		}
		for id := range s.reservations.active[key] {
			if !now.Before(s.reservations.holds[id].hold.ExpiresAt) {
				row.AvailableSeats++
			}
		}
		results = append(results, row)
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].TrainNumber == results[j].TrainNumber {
			return results[i].Class < results[j].Class
		}
		return results[i].TrainNumber < results[j].TrainNumber
	})
	return results, nil
}

func memoryReplay[T any](r *memoryReservations, owner int64, operation string, retry models.Retry) (T, bool, error) {
	var empty T
	record, exists := r.retries[retryKey{owner, operation, retry.Key}]
	if !exists {
		return empty, false, nil
	}
	if record.fingerprint != retry.Fingerprint {
		return empty, true, ErrKeyConflict
	}
	return record.response.(T), true, nil
}

func (r *memoryReservations) remember(owner int64, operation string, retry models.Retry, response any) {
	if retry.Key != "" {
		r.retries[retryKey{owner, operation, retry.Key}] = memoryRetry{retry.Fingerprint, response}
	}
}

func (r *memoryReservations) restoreHold(record memoryHold, status string) models.Hold {
	hold := record.hold
	key := hold.InventoryKey()
	row := r.inventory[key]
	row.AvailableSeats++
	r.inventory[key] = row
	hold.Status = status
	r.holds[hold.ID] = memoryHold{record.owner, hold}
	delete(r.active[key], hold.ID)
	return hold
}

func (r *memoryReservations) expire(record memoryHold, now time.Time) models.Hold {
	if record.hold.Status == models.HoldActive && !now.Before(record.hold.ExpiresAt) {
		return r.restoreHold(record, models.HoldExpired)
	}
	return record.hold
}

func (s *MemoryStore) CreateHold(ctx context.Context, owner int64, req models.HoldRequest, policy models.HoldPolicy, retry models.Retry) (models.Hold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := &s.reservations
	if err := ctx.Err(); err != nil {
		return models.Hold{}, err
	}
	if result, found, err := memoryReplay[models.Hold](r, owner, "create_hold", retry); found {
		return result, err
	}
	key := models.InventoryKey{TrainNumber: req.TrainNumber, TravelDate: req.TravelDate, Class: req.Class}
	row, exists := r.inventory[key]
	if !exists || row.Source != req.Source || row.Destination != req.Destination {
		return models.Hold{}, ErrNotFound
	}
	now := time.Now()
	deadline, err := holdDeadline(now, policy)
	if err != nil {
		return models.Hold{}, err
	}
	for id := range r.active[key] {
		r.expire(r.holds[id], now)
	}
	row = r.inventory[key]
	if row.AvailableSeats == 0 {
		return models.Hold{}, ErrNoSeats
	}
	row.AvailableSeats--
	r.inventory[key] = row
	hold := makeHold(req, deadline)
	hold.ID = r.nextHoldID
	r.nextHoldID++
	r.holds[hold.ID] = memoryHold{owner, hold}
	if r.active[key] == nil {
		r.active[key] = make(map[int64]struct{})
	}
	r.active[key][hold.ID] = struct{}{}
	r.remember(owner, "create_hold", retry, hold)
	return hold, nil
}

func (s *MemoryStore) GetHold(_ context.Context, owner, id int64) (models.Hold, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, exists := s.reservations.holds[id]
	if !exists || record.owner != owner {
		return models.Hold{}, ErrNotFound
	}
	hold := record.hold
	if hold.Status == models.HoldActive && !time.Now().Before(hold.ExpiresAt) {
		hold.Status = models.HoldExpired
	}
	return hold, nil
}

func (s *MemoryStore) ReleaseHold(ctx context.Context, owner, id int64) (models.Hold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return models.Hold{}, err
	}
	r := &s.reservations
	record, exists := r.holds[id]
	if !exists || record.owner != owner {
		return models.Hold{}, ErrNotFound
	}
	hold := r.expire(record, time.Now())
	switch hold.Status {
	case models.HoldConfirmed:
		return models.Hold{}, ErrHoldState
	case models.HoldActive:
		return r.restoreHold(record, models.HoldReleased), nil
	default:
		return hold, nil
	}
}

func (s *MemoryStore) ConfirmHold(ctx context.Context, owner, id int64, retry models.Retry) (models.Booking, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return models.Booking{}, err
	}
	r := &s.reservations
	if result, found, err := memoryReplay[models.Booking](r, owner, "confirm_hold", retry); found {
		return result, err
	}
	record, exists := r.holds[id]
	if !exists || record.owner != owner {
		return models.Booking{}, ErrNotFound
	}
	hold := r.expire(record, time.Now())
	var booking models.Booking
	switch hold.Status {
	case models.HoldExpired:
		return booking, ErrExpired
	case models.HoldReleased:
		return booking, ErrHoldState
	case models.HoldConfirmed:
		booking = s.bookings[hold.BookingID]
	default:
		booking = bookingFromHold(owner, hold)
		booking.ID = s.nextBookingID
		s.nextBookingID++
		s.bookings[booking.ID] = booking
		hold.Status, hold.BookingID = models.HoldConfirmed, booking.ID
		r.holds[id] = memoryHold{owner, hold}
		delete(r.active[hold.InventoryKey()], id)
	}
	r.remember(owner, "confirm_hold", retry, booking)
	return booking, nil
}

func (s *MemoryStore) ExpireHolds(ctx context.Context, limit int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, ids := range s.reservations.active {
		for id := range ids {
			if limit == 0 || ctx.Err() != nil {
				return ctx.Err()
			}
			record := s.reservations.holds[id]
			if !now.Before(record.hold.ExpiresAt) {
				s.reservations.restoreHold(record, models.HoldExpired)
				limit--
			}
		}
	}
	return ctx.Err()
}

func (s *MemoryStore) ListOwnedBookings(_ context.Context, owner int64) ([]models.Booking, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	bookings := make([]models.Booking, 0)
	for _, booking := range s.bookings {
		if owner > 0 && booking.OwnerID == owner {
			bookings = append(bookings, booking)
		}
	}
	sort.Slice(bookings, func(i, j int) bool { return bookings[i].ID < bookings[j].ID })
	return bookings, nil
}

func (s *MemoryStore) GetOwnedBooking(_ context.Context, owner int64, id int) (models.Booking, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	booking, exists := s.bookings[id]
	if owner <= 0 || !exists || booking.OwnerID != owner {
		return models.Booking{}, ErrNotFound
	}
	return booking, nil
}

func (s *MemoryStore) CancelOwnedBooking(ctx context.Context, owner int64, id int) (models.Booking, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return models.Booking{}, err
	}
	booking, exists := s.bookings[id]
	if owner <= 0 || !exists || booking.OwnerID != owner {
		return models.Booking{}, ErrNotFound
	}
	if booking.Status != models.BookingCancelled {
		key := models.InventoryKey{TrainNumber: booking.TrainNumber, TravelDate: booking.TravelDate, Class: booking.Class}
		row := s.reservations.inventory[key]
		row.AvailableSeats++
		s.reservations.inventory[key] = row
		booking.Status = models.BookingCancelled
		s.bookings[id] = booking
	}
	return booking, nil
}
