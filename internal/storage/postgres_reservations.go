package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/eklavyakiit/tatkal/internal/models"
)

func (s *PostgresStore) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *PostgresStore) CreateAccount(ctx context.Context, account models.Account) (models.Account, error) {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO accounts (email,password_hash) VALUES ($1,$2)
		ON CONFLICT (email) DO NOTHING RETURNING id`, account.Email, account.PasswordHash).Scan(&account.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Account{}, ErrEmailTaken
	}
	return account, err
}

func (s *PostgresStore) FindAccount(ctx context.Context, email string) (models.Account, error) {
	var account models.Account
	err := s.db.QueryRowContext(ctx, "SELECT id,email,password_hash FROM accounts WHERE email=$1", email).
		Scan(&account.ID, &account.Email, &account.PasswordHash)
	return account, recordError(err)
}

func recordError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *PostgresStore) Search(ctx context.Context, query models.Search) ([]models.Departure, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.train_number,t.train_name,d.source,d.destination,to_char(i.travel_date,'YYYY-MM-DD'),
		       i.class,i.capacity,i.available_seats + (
		           SELECT count(*) FROM holds h
		           WHERE (h.train_number,h.travel_date,h.class)=(i.train_number,i.travel_date,i.class)
		             AND h.status='HELD' AND h.expires_at <= statement_timestamp())
		FROM dated_inventory i
		JOIN departures d USING (train_number,travel_date)
		JOIN trains t USING (train_number)
		WHERE d.source=$1 AND d.destination=$2 AND d.travel_date=$3 AND ($4='' OR i.class=$4)
		ORDER BY i.train_number COLLATE "C", i.class COLLATE "C"`, query.Source, query.Destination, query.TravelDate, query.Class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]models.Departure, 0)
	for rows.Next() {
		var row models.Departure
		err := rows.Scan(&row.TrainNumber, &row.TrainName, &row.Source, &row.Destination, &row.TravelDate,
			&row.Class, &row.Capacity, &row.AvailableSeats)
		if err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	return results, rows.Err()
}

func postgresReplay[T any](ctx context.Context, tx *sql.Tx, owner int64, operation string, retry models.Retry) (T, bool, error) {
	var result T
	if retry.Key == "" {
		return result, false, nil
	}
	// serialize keyed writes for the same account until their response is persisted
	var accountID int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE id=$1 FOR NO KEY UPDATE", owner).Scan(&accountID)
	if err != nil {
		return result, false, recordError(err)
	}
	var fingerprint string
	var response []byte
	err = tx.QueryRowContext(ctx, `
		SELECT fingerprint,response FROM idempotency_records
		WHERE owner_id=$1 AND operation=$2 AND request_key=$3`, owner, operation, retry.Key).Scan(&fingerprint, &response)
	if errors.Is(err, sql.ErrNoRows) {
		return result, false, nil
	}
	if err != nil {
		return result, false, err
	}
	if fingerprint != retry.Fingerprint {
		return result, true, ErrKeyConflict
	}
	err = json.Unmarshal(response, &result)
	return result, true, err
}

func rememberPostgres(ctx context.Context, tx *sql.Tx, owner int64, operation string, retry models.Retry, response any) error {
	if retry.Key == "" {
		return nil
	}
	data, err := json.Marshal(response)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO idempotency_records (owner_id,operation,request_key,fingerprint,response)
		VALUES ($1,$2,$3,$4,$5::jsonb)`, owner, operation, retry.Key, retry.Fingerprint, string(data))
	return err
}

func postgresNow(ctx context.Context, tx *sql.Tx) (time.Time, error) {
	var now time.Time
	err := tx.QueryRowContext(ctx, "SELECT clock_timestamp()").Scan(&now)
	return now, err
}

func (s *PostgresStore) CreateHold(ctx context.Context, owner int64, req models.HoldRequest, policy models.HoldPolicy, retry models.Retry) (models.Hold, error) {
	var hold models.Hold
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return hold, err
	}
	defer tx.Rollback()
	if prior, found, err := postgresReplay[models.Hold](ctx, tx, owner, "create_hold", retry); found || err != nil {
		return prior, err
	}

	// acquire the inventory lock before touching holds for the same train/date/class
	var available int
	err = tx.QueryRowContext(ctx, `
		SELECT i.available_seats FROM dated_inventory i JOIN departures d USING (train_number,travel_date)
		WHERE i.train_number=$1 AND i.travel_date=$2 AND i.class=$3 AND d.source=$4 AND d.destination=$5
		FOR NO KEY UPDATE OF i`, req.TrainNumber, req.TravelDate, req.Class, req.Source, req.Destination).Scan(&available)
	if err != nil {
		return hold, recordError(err)
	}
	now, err := postgresNow(ctx, tx)
	if err != nil {
		return hold, err
	}
	deadline, err := holdDeadline(now, policy)
	if err != nil {
		return hold, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE holds SET status='EXPIRED' WHERE train_number=$1 AND travel_date=$2 AND class=$3
		AND status='HELD' AND expires_at <= $4`, req.TrainNumber, req.TravelDate, req.Class, now)
	if err != nil {
		return hold, err
	}
	expired, err := result.RowsAffected()
	if err != nil {
		return hold, err
	}
	var remaining int
	err = tx.QueryRowContext(ctx, `
		UPDATE dated_inventory SET available_seats=available_seats+$4::integer-1
		WHERE train_number=$1 AND travel_date=$2 AND class=$3 AND available_seats+$4::integer > 0
		RETURNING available_seats`, req.TrainNumber, req.TravelDate, req.Class, expired).Scan(&remaining)
	if errors.Is(err, sql.ErrNoRows) {
		return hold, ErrNoSeats
	}
	if err != nil {
		return hold, err
	}
	hold = makeHold(req, deadline)
	err = tx.QueryRowContext(ctx, `
		INSERT INTO holds (owner_id,passenger_name,train_number,travel_date,source,destination,class,status,expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		owner, hold.PassengerName, hold.TrainNumber, hold.TravelDate, hold.Source, hold.Destination, hold.Class, hold.Status, hold.ExpiresAt).Scan(&hold.ID)
	if err != nil {
		return models.Hold{}, err
	}
	if err := rememberPostgres(ctx, tx, owner, "create_hold", retry, hold); err != nil {
		return models.Hold{}, err
	}
	return hold, tx.Commit()
}

const holdColumns = "id, passenger_name, train_number, source, destination, to_char(travel_date,'YYYY-MM-DD'), class, status, expires_at, COALESCE(booking_id,0)"

func scanHold(row rowScanner) (models.Hold, error) {
	var h models.Hold
	err := row.Scan(&h.ID, &h.PassengerName, &h.TrainNumber, &h.Source, &h.Destination, &h.TravelDate, &h.Class, &h.Status, &h.ExpiresAt, &h.BookingID)
	h.ExpiresAt = h.ExpiresAt.UTC()
	return h, recordError(err)
}

func (s *PostgresStore) GetHold(ctx context.Context, owner, id int64) (models.Hold, error) {
	// a read can report logical expiry before the worker releases the seat
	return scanHold(s.db.QueryRowContext(ctx, `
		SELECT id,passenger_name,train_number,source,destination,to_char(travel_date,'YYYY-MM-DD'),class,
		       CASE WHEN status='HELD' AND expires_at <= statement_timestamp() THEN 'EXPIRED' ELSE status END,
		       expires_at,COALESCE(booking_id,0)
		FROM holds WHERE id=$1 AND owner_id=$2`, id, owner))
}

func lockHold(ctx context.Context, tx *sql.Tx, owner, id int64) (models.Hold, error) {
	var available int
	err := tx.QueryRowContext(ctx, `
		SELECT i.available_seats
		FROM holds h JOIN dated_inventory i USING (train_number,travel_date,class)
		WHERE h.id=$1 AND h.owner_id=$2 FOR NO KEY UPDATE OF i`, id, owner).Scan(&available)
	if err != nil {
		return models.Hold{}, recordError(err)
	}
	return scanHold(tx.QueryRowContext(ctx, "SELECT "+holdColumns+" FROM holds WHERE id=$1 AND owner_id=$2 FOR UPDATE", id, owner))
}

func restoreDatedSeat(ctx context.Context, tx *sql.Tx, key models.InventoryKey) error {
	var available int
	return tx.QueryRowContext(ctx, `
		UPDATE dated_inventory SET available_seats=available_seats+1
		WHERE train_number=$1 AND travel_date=$2 AND class=$3 RETURNING available_seats`,
		key.TrainNumber, key.TravelDate, key.Class).Scan(&available)
}

func returnHeldSeat(ctx context.Context, tx *sql.Tx, hold models.Hold, status string) (models.Hold, error) {
	updated, err := scanHold(tx.QueryRowContext(ctx, `
		UPDATE holds SET status=$2 WHERE id=$1 AND status='HELD' RETURNING `+holdColumns, hold.ID, status))
	if err != nil {
		return models.Hold{}, err
	}
	return updated, restoreDatedSeat(ctx, tx, hold.InventoryKey())
}

func (s *PostgresStore) ReleaseHold(ctx context.Context, owner, id int64) (models.Hold, error) {
	return s.releaseHold(ctx, owner, id, false)
}

func (s *PostgresStore) releaseHold(ctx context.Context, owner, id int64, expiryOnly bool) (models.Hold, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return models.Hold{}, err
	}
	defer tx.Rollback()
	hold, err := lockHold(ctx, tx, owner, id)
	if err != nil {
		return models.Hold{}, err
	}
	if hold.Status == models.HoldConfirmed && !expiryOnly {
		return models.Hold{}, ErrHoldState
	}
	if hold.Status != models.HoldActive {
		return hold, nil
	}
	now, err := postgresNow(ctx, tx)
	if err != nil {
		return models.Hold{}, err
	}
	status := models.HoldReleased
	if !now.Before(hold.ExpiresAt) {
		status = models.HoldExpired
	} else if expiryOnly {
		return hold, nil
	}
	hold, err = returnHeldSeat(ctx, tx, hold, status)
	if err != nil {
		return models.Hold{}, err
	}
	return hold, tx.Commit()
}

func (s *PostgresStore) ConfirmHold(ctx context.Context, owner, id int64, retry models.Retry) (models.Booking, error) {
	var booking models.Booking
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return booking, err
	}
	defer tx.Rollback()
	if prior, found, err := postgresReplay[models.Booking](ctx, tx, owner, "confirm_hold", retry); found || err != nil {
		return prior, err
	}
	hold, err := lockHold(ctx, tx, owner, id)
	if err != nil {
		return booking, err
	}
	switch hold.Status {
	case models.HoldExpired:
		return booking, ErrExpired
	case models.HoldReleased:
		return booking, ErrHoldState
	case models.HoldConfirmed:
		booking, err = scanOwnedBooking(tx.QueryRowContext(ctx, ownedBookingSelect+" WHERE owner_id=$1 AND id=$2", owner, hold.BookingID))
	default:
		now, clockErr := postgresNow(ctx, tx)
		if clockErr != nil {
			return booking, clockErr
		}
		if !now.Before(hold.ExpiresAt) {
			if _, err := returnHeldSeat(ctx, tx, hold, models.HoldExpired); err != nil {
				return booking, err
			}
			if err := tx.Commit(); err != nil {
				return booking, err
			}
			return booking, ErrExpired
		}
		booking = bookingFromHold(owner, hold)
		err = tx.QueryRowContext(ctx, `
			INSERT INTO bookings (owner_id,travel_date,passenger_name,train_number,source,destination,class,status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, owner, booking.TravelDate, booking.PassengerName,
			booking.TrainNumber, booking.Source, booking.Destination, booking.Class, booking.Status).Scan(&booking.ID)
		if err != nil {
			return models.Booking{}, err
		}
		var confirmedID int64
		err = tx.QueryRowContext(ctx, `
			UPDATE holds SET status='CONFIRMED',booking_id=$2 WHERE id=$1 AND status='HELD' RETURNING id`, id, booking.ID).
			Scan(&confirmedID)
	}
	if err != nil {
		return models.Booking{}, err
	}
	if err := rememberPostgres(ctx, tx, owner, "confirm_hold", retry, booking); err != nil {
		return models.Booking{}, err
	}
	return booking, tx.Commit()
}

func (s *PostgresStore) ExpireHolds(ctx context.Context, limit int) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,owner_id FROM holds WHERE status='HELD' AND expires_at <= statement_timestamp()
		ORDER BY expires_at,id LIMIT $1`, limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	type candidate struct{ id, owner int64 }
	batch := make([]candidate, 0, limit)
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.owner); err != nil {
			return err
		}
		batch = append(batch, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, c := range batch {
		if _, err := s.releaseHold(ctx, c.owner, c.id, true); err != nil {
			return err
		}
	}
	return nil
}

const ownedBookingColumns = bookingColumns + ", to_char(travel_date,'YYYY-MM-DD'), owner_id"
const ownedBookingSelect = "SELECT " + ownedBookingColumns + " FROM bookings"

func scanOwnedBooking(row rowScanner) (models.Booking, error) {
	var b models.Booking
	err := row.Scan(&b.ID, &b.PassengerName, &b.TrainNumber, &b.Source, &b.Destination, &b.Class, &b.Status, &b.TravelDate, &b.OwnerID)
	return b, recordError(err)
}

func (s *PostgresStore) GetOwnedBooking(ctx context.Context, owner int64, id int) (models.Booking, error) {
	return scanOwnedBooking(s.db.QueryRowContext(ctx, ownedBookingSelect+" WHERE owner_id=$1 AND id=$2", owner, id))
}

func (s *PostgresStore) ListOwnedBookings(ctx context.Context, owner int64) ([]models.Booking, error) {
	rows, err := s.db.QueryContext(ctx, ownedBookingSelect+" WHERE owner_id=$1 ORDER BY id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bookings := make([]models.Booking, 0)
	for rows.Next() {
		b, err := scanOwnedBooking(rows)
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, b)
	}
	return bookings, rows.Err()
}

func (s *PostgresStore) CancelOwnedBooking(ctx context.Context, owner int64, id int) (models.Booking, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return models.Booking{}, err
	}
	defer tx.Rollback()
	booking, err := scanOwnedBooking(tx.QueryRowContext(ctx, `
		UPDATE bookings SET status='CANCELLED' WHERE owner_id=$1 AND id=$2 AND status='CONFIRMED'
		RETURNING `+ownedBookingColumns, owner, id))
	if errors.Is(err, ErrNotFound) {
		return scanOwnedBooking(tx.QueryRowContext(ctx, ownedBookingSelect+" WHERE owner_id=$1 AND id=$2", owner, id))
	}
	if err != nil {
		return models.Booking{}, err
	}
	key := models.InventoryKey{TrainNumber: booking.TrainNumber, TravelDate: booking.TravelDate, Class: booking.Class}
	if err := restoreDatedSeat(ctx, tx, key); err != nil {
		return models.Booking{}, err
	}
	return booking, tx.Commit()
}
