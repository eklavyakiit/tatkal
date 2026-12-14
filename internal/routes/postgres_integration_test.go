package routes_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/eklavyakiit/tatkal/internal/handlers"
	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/routes"
	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/storage"
	_ "github.com/lib/pq"
)

func TestPostgresConcurrencyAndPersistence(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to a PostgreSQL URL with schema creation privileges")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	admin, err := sql.Open("postgres", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	schema := fmt.Sprintf("tatkal_test_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	}()

	dsn, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	query := dsn.Query()
	query.Set("search_path", schema)
	dsn.RawQuery = query.Encode()

	openRouter := func() (*sql.DB, http.Handler) {
		t.Helper()
		db, err := sql.Open("postgres", dsn.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		db.SetMaxOpenConns(5)
		store := storage.NewPostgresStore(db)
		if err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		return db, routes.NewRouter(
			handlers.NewTrainHandler(services.NewTrainService(store)),
			handlers.NewBookingHandler(services.NewBookingService(store)),
		)
	}

	db1, router1 := openRouter()
	db2, router2 := openRouter()
	request(t, router1, http.MethodGet, "/trains", "", http.StatusOK)
	request(t, router2, http.MethodGet, "/bookings/1001", "", http.StatusNotFound)
	request(t, router1, http.MethodDelete, "/bookings/1001", "", http.StatusNotFound)
	request(t, router2, http.MethodDelete, "/api/v1/bookings/0", "", http.StatusBadRequest)
	checkConcurrentLifecycle(t, router1, router2)

	db1.Close()
	db2.Close()
	reopened, router := openRouter()
	defer reopened.Close()
	train := decode[models.Train](t, request(t, router, http.MethodGet, "/trains/12801", "", http.StatusOK))
	bookings := decode[[]models.Booking](t, request(t, router, http.MethodGet, "/bookings", "", http.StatusOK))
	if train.Seats["SL"] != 0 || len(bookings) != 6 || bookings[0].Status != models.BookingCancelled {
		t.Fatalf("state changed after reopening database: train=%+v bookings=%+v", train, bookings)
	}
	for _, booking := range bookings[1:] {
		if booking.Status != models.BookingConfirmed {
			t.Fatalf("expected confirmed booking after reopening: %+v", booking)
		}
	}
}
