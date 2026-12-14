package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eklavyakiit/tatkal/internal/handlers"
	"github.com/eklavyakiit/tatkal/internal/routes"
	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/storage"
	_ "github.com/lib/pq"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := readConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var store storage.Store
	mode := "memory"
	if cfg.databaseURL != "" {
		db, err := sql.Open("postgres", cfg.databaseURL)
		if err != nil {
			return errors.New("could not configure PostgreSQL from DATABASE_URL")
		}
		defer db.Close()
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxIdleTime(5 * time.Minute)
		postgres := storage.NewPostgresStore(db)
		if err := initializePostgres(ctx, postgres); err != nil {
			return err
		}
		store, mode = postgres, "postgres"
	} else {
		store = storage.NewMemoryStore()
	}

	train := handlers.NewTrainHandler(services.NewTrainService(store))
	legacy := handlers.NewBookingHandler(services.NewBookingService(store))
	api := handlers.NewAPI(services.NewAuthService(store, cfg.secret, cfg.tokenTTL),
		services.NewReservationService(store, cfg.opening, cfg.holdTTL))
	router := routes.NewAPIRouter(train, legacy, api, store, cfg.compatibility)
	server := &http.Server{
		Addr: cfg.address, Handler: routes.WithRuntime(router, cfg.origins),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}

	workerCtx, cancelWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		cleanExpired(workerCtx, store)
	}()
	defer func() { cancelWorker(); <-workerDone }()

	serverDone := make(chan error, 1)
	go func() { serverDone <- server.ListenAndServe() }()
	slog.Info("server starting", "address", cfg.address, "storage", mode, "local_compatibility", cfg.compatibility)

	select {
	case err := <-serverDone:
		return err
	case <-ctx.Done():
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			server.Close()
			return fmt.Errorf("graceful HTTP shutdown: %w", err)
		}
		return nil
	}
}

func initializePostgres(parent context.Context, store *storage.PostgresStore) error {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	if err := store.Ping(ctx); err != nil {
		return errors.New("PostgreSQL connection failed; check DATABASE_URL, credentials and database availability")
	}
	if err := store.Migrate(ctx); err != nil {
		var state interface{ SQLState() string }
		if errors.As(err, &state) {
			return fmt.Errorf("PostgreSQL migration failed (SQLSTATE %s); check migration permissions and schema", state.SQLState())
		}
		return errors.New("PostgreSQL migration failed; check schema, permissions and startup timeout")
	}
	return nil
}

func cleanExpired(ctx context.Context, store storage.Store) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		batch, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := store.ExpireHolds(batch, 50)
		cancel()
		if err != nil && ctx.Err() == nil {
			var state interface{ SQLState() string }
			if errors.As(err, &state) {
				slog.Error("hold expiry cleanup failed", "sqlstate", state.SQLState())
			} else {
				slog.Error("hold expiry cleanup failed", "timeout", errors.Is(err, context.DeadlineExceeded))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
