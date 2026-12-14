package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/storage"
	"github.com/eklavyakiit/tatkal/internal/utils"
)

type API struct {
	auth         *services.AuthService
	reservations *services.ReservationService
}

func NewAPI(auth *services.AuthService, reservations *services.ReservationService) *API {
	return &API{auth: auth, reservations: reservations}
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func decodeJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(value)
	if err == nil {
		err = decoder.Decode(new(any))
		if err == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		utils.WriteError(w, http.StatusRequestEntityTooLarge, "request body is too large")
	} else {
		utils.WriteError(w, http.StatusBadRequest, "expected one JSON object with known fields")
	}
	return false
}

func respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	if err == nil {
		utils.WriteJSON(w, status, value)
		return
	}
	switch {
	case errors.Is(err, services.ErrInvalidInput):
		utils.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrAuthentication):
		w.Header().Set("WWW-Authenticate", "Bearer")
		utils.WriteError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, storage.ErrNotFound):
		utils.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, storage.ErrExpired):
		utils.WriteError(w, http.StatusGone, err.Error())
	case errors.Is(err, storage.ErrNoSeats), errors.Is(err, storage.ErrHoldState),
		errors.Is(err, storage.ErrKeyConflict), errors.Is(err, storage.ErrWindow), errors.Is(err, storage.ErrEmailTaken):
		utils.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		utils.WriteError(w, http.StatusGatewayTimeout, "request deadline exceeded")
	default:
		slog.ErrorContext(r.Context(), "api operation failed", "request_id", w.Header().Get("X-Request-ID"), "error_type", errorType(err))
		utils.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}

func errorType(err error) string {
	var state interface{ SQLState() string }
	if errors.As(err, &state) {
		return state.SQLState()
	}
	return "internal"
}

func (a *API) Register(w http.ResponseWriter, r *http.Request) {
	var input *credentials
	if !decodeJSON(w, r, &input) {
		return
	}
	if input == nil {
		utils.WriteError(w, http.StatusBadRequest, "expected a credentials object")
		return
	}
	account, err := a.auth.Register(r.Context(), input.Email, input.Password)
	respond(w, r, http.StatusCreated, account, err)
}

func (a *API) Login(w http.ResponseWriter, r *http.Request) {
	var input *credentials
	if !decodeJSON(w, r, &input) {
		return
	}
	if input == nil {
		utils.WriteError(w, http.StatusBadRequest, "expected a credentials object")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	login, err := a.auth.Login(r.Context(), input.Email, input.Password)
	respond(w, r, http.StatusOK, login, err)
}

func (a *API) Search(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "malformed search query")
		return
	}
	results, err := a.reservations.Search(r.Context(), models.Search{
		Source: query.Get("source"), Destination: query.Get("destination"),
		TravelDate: query.Get("travel_date"), Class: query.Get("class"),
	})
	respond(w, r, http.StatusOK, results, err)
}

func (a *API) RequireAuth(next func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if len(r.Header.Values("Authorization")) != 1 {
			respond(w, r, 0, nil, services.ErrAuthentication)
			return
		}
		owner, err := a.auth.Authenticate(r.Header.Get("Authorization"))
		if err != nil {
			respond(w, r, 0, nil, err)
			return
		}
		next(w, r, owner)
	}
}

func (a *API) DirectBookingDisabled(w http.ResponseWriter, _ *http.Request, _ int64) {
	w.Header().Set("Allow", "GET, HEAD")
	utils.WriteError(w, http.StatusMethodNotAllowed, "confirm a hold to create a booking")
}

func readKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) == 0 {
		return "", true
	}
	if len(values) != 1 || values[0] == "" {
		utils.WriteError(w, http.StatusBadRequest, "send a single nonempty Idempotency-Key")
		return "", false
	}
	return values[0], true
}

func (a *API) CreateHold(w http.ResponseWriter, r *http.Request, owner int64) {
	key, ok := readKey(w, r)
	if !ok {
		return
	}
	var input *models.HoldRequest
	if !decodeJSON(w, r, &input) {
		return
	}
	if input == nil {
		utils.WriteError(w, http.StatusBadRequest, "expected a hold object")
		return
	}
	hold, err := a.reservations.CreateHold(r.Context(), owner, *input, key)
	respond(w, r, http.StatusCreated, hold, err)
}

func readHoldID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		utils.WriteError(w, http.StatusBadRequest, "invalid hold ID")
		return 0, false
	}
	return id, true
}

func (a *API) GetHold(w http.ResponseWriter, r *http.Request, owner int64) {
	id, ok := readHoldID(w, r)
	if !ok {
		return
	}
	hold, err := a.reservations.GetHold(r.Context(), owner, id)
	respond(w, r, http.StatusOK, hold, err)
}

func (a *API) ReleaseHold(w http.ResponseWriter, r *http.Request, owner int64) {
	id, ok := readHoldID(w, r)
	if !ok || !emptyBody(w, r) {
		return
	}
	hold, err := a.reservations.ReleaseHold(r.Context(), owner, id)
	respond(w, r, http.StatusOK, hold, err)
}

func emptyBody(w http.ResponseWriter, r *http.Request) bool {
	if r.Body == nil {
		return true
	}
	var first [1]byte
	n, err := io.ReadFull(r.Body, first[:])
	if n == 0 && err == io.EOF {
		return true
	}
	utils.WriteError(w, http.StatusBadRequest, "request body must be empty")
	return false
}

func (a *API) ConfirmHold(w http.ResponseWriter, r *http.Request, owner int64) {
	id, ok := readHoldID(w, r)
	if !ok {
		return
	}
	key, ok := readKey(w, r)
	if !ok || !emptyBody(w, r) {
		return
	}
	booking, err := a.reservations.ConfirmHold(r.Context(), owner, id, key)
	respond(w, r, http.StatusOK, booking, err)
}

func (a *API) ListBookings(w http.ResponseWriter, r *http.Request, owner int64) {
	bookings, err := a.reservations.ListBookings(r.Context(), owner)
	respond(w, r, http.StatusOK, bookings, err)
}

func readBookingID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		utils.WriteError(w, http.StatusBadRequest, "invalid booking ID")
		return 0, false
	}
	return id, true
}

func (a *API) GetBooking(w http.ResponseWriter, r *http.Request, owner int64) {
	id, ok := readBookingID(w, r)
	if !ok {
		return
	}
	booking, err := a.reservations.GetBooking(r.Context(), owner, id)
	respond(w, r, http.StatusOK, booking, err)
}

func (a *API) CancelBooking(w http.ResponseWriter, r *http.Request, owner int64) {
	id, ok := readBookingID(w, r)
	if !ok || !emptyBody(w, r) {
		return
	}
	booking, err := a.reservations.CancelBooking(r.Context(), owner, id)
	respond(w, r, http.StatusOK, booking, err)
}
