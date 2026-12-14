package storage

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/eklavyakiit/tatkal/internal/models"
)

//go:embed migrations/*.sql
var migrations embed.FS

type PostgresStore struct {
	db *sql.DB
}

var _ Store = (*PostgresStore)(nil)

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// migrate the schema and seed data once, even if two servers start together
func (s *PostgresStore) Migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// serialize migrations across api processes
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(12801001)"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS tatkal_migrations (version integer PRIMARY KEY)"); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	previous := 0
	for _, file := range files {
		prefix, _, found := strings.Cut(file.Name(), "_")
		version, err := strconv.Atoi(prefix)
		if !found || err != nil || version <= previous {
			return fmt.Errorf("invalid migration name %q", file.Name())
		}
		previous = version
		var applied bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM tatkal_migrations WHERE version = $1)", version).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		body, err := migrations.ReadFile("migrations/" + file.Name())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("apply migration %s: %w", file.Name(), err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO tatkal_migrations VALUES ($1)", version); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *PostgresStore) CreateBooking(ctx context.Context, booking models.Booking) (models.Booking, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return models.Booking{}, err
	}
	defer tx.Rollback()

	// postgres rechecks seat availability after waiting for a concurrent update
	var remaining int
	err = tx.QueryRowContext(ctx, `
        UPDATE seat_inventory SET available_seats = available_seats - 1
        WHERE train_number = $1 AND class = $2 AND available_seats > 0
        RETURNING available_seats`, booking.TrainNumber, booking.Class).Scan(&remaining)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Booking{}, bookingUnavailable(ctx, tx, booking)
	}
	if err != nil {
		return models.Booking{}, fmt.Errorf("reserve seat: %w", err)
	}

	booking.Status = models.BookingConfirmed
	err = tx.QueryRowContext(ctx, `
        INSERT INTO bookings (passenger_name, train_number, source, destination, class, status)
        VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		booking.PassengerName, booking.TrainNumber, booking.Source, booking.Destination, booking.Class, booking.Status,
	).Scan(&booking.ID)
	if err != nil {
		return models.Booking{}, fmt.Errorf("insert booking: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return models.Booking{}, fmt.Errorf("commit booking: %w", err)
	}
	return booking, nil
}

func bookingUnavailable(ctx context.Context, tx *sql.Tx, booking models.Booking) error {
	var trainExists, classExists bool
	err := tx.QueryRowContext(ctx, `
        SELECT EXISTS (SELECT 1 FROM trains WHERE train_number = $1),
               EXISTS (SELECT 1 FROM seat_inventory WHERE train_number = $1 AND class = $2)`,
		booking.TrainNumber, booking.Class).Scan(&trainExists, &classExists)
	switch {
	case err != nil:
		return err
	case !trainExists:
		return ErrTrainNotFound
	case !classExists:
		return ErrInvalidClass
	default:
		return ErrNoSeats
	}
}

const bookingColumns = "id, passenger_name, train_number, source, destination, class, status"

func (s *PostgresStore) CancelBooking(ctx context.Context, id int) (models.Booking, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return models.Booking{}, false, err
	}
	defer tx.Rollback()

	// only the request that changes the status can restore a seat
	booking, err := scanBooking(tx.QueryRowContext(ctx, `
        UPDATE bookings SET status = $2 WHERE id = $1 AND status = $3 AND owner_id IS NULL
        RETURNING `+bookingColumns, id, models.BookingCancelled, models.BookingConfirmed))
	if errors.Is(err, sql.ErrNoRows) {
		booking, err = scanBooking(tx.QueryRowContext(ctx, "SELECT "+bookingColumns+" FROM bookings WHERE id = $1 AND owner_id IS NULL", id))
		return bookingResult(booking, err)
	}
	if err != nil {
		return models.Booking{}, false, err
	}
	_, err = tx.ExecContext(ctx, `
        UPDATE seat_inventory SET available_seats = available_seats + 1
        WHERE train_number = $1 AND class = $2`, booking.TrainNumber, booking.Class)
	if err != nil {
		return models.Booking{}, false, fmt.Errorf("restore seat: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return models.Booking{}, false, fmt.Errorf("commit cancellation: %w", err)
	}
	return booking, true, nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanBooking(row rowScanner) (models.Booking, error) {
	var b models.Booking
	err := row.Scan(&b.ID, &b.PassengerName, &b.TrainNumber, &b.Source, &b.Destination, &b.Class, &b.Status)
	return b, err
}

func bookingResult(booking models.Booking, err error) (models.Booking, bool, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return models.Booking{}, false, nil
	}
	return booking, err == nil, err
}

func (s *PostgresStore) GetBooking(ctx context.Context, id int) (models.Booking, bool, error) {
	return bookingResult(scanBooking(s.db.QueryRowContext(ctx, "SELECT "+bookingColumns+" FROM bookings WHERE id = $1 AND owner_id IS NULL", id)))
}

func (s *PostgresStore) GetAllBookings(ctx context.Context) ([]models.Booking, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+bookingColumns+" FROM bookings WHERE owner_id IS NULL ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookings := make([]models.Booking, 0)
	for rows.Next() {
		booking, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, booking)
	}
	return bookings, rows.Err()
}

const trainColumns = `
    SELECT train_number, train_name, COALESCE(
        (SELECT json_object_agg(class, available_seats) FROM seat_inventory
         WHERE seat_inventory.train_number = trains.train_number), '{}'::json)
    FROM trains`

func scanTrain(row rowScanner) (models.Train, error) {
	var train models.Train
	var seats []byte
	if err := row.Scan(&train.TrainNumber, &train.TrainName, &seats); err != nil {
		return models.Train{}, err
	}
	err := json.Unmarshal(seats, &train.Seats)
	return train, err
}

func (s *PostgresStore) GetTrain(ctx context.Context, number string) (models.Train, bool, error) {
	train, err := scanTrain(s.db.QueryRowContext(ctx, trainColumns+" WHERE train_number = $1", number))
	if errors.Is(err, sql.ErrNoRows) {
		return models.Train{}, false, nil
	}
	return train, err == nil, err
}

func (s *PostgresStore) GetAllTrains(ctx context.Context) ([]models.Train, error) {
	rows, err := s.db.QueryContext(ctx, trainColumns+" ORDER BY train_number")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	trains := make([]models.Train, 0)
	for rows.Next() {
		train, err := scanTrain(rows)
		if err != nil {
			return nil, err
		}
		trains = append(trains, train)
	}
	return trains, rows.Err()
}
