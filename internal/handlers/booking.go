package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/storage"
	"github.com/eklavyakiit/tatkal/internal/utils"
)

type BookingHandler struct{ service *services.BookingService }

func NewBookingHandler(service *services.BookingService) *BookingHandler {
	return &BookingHandler{service: service}
}

func (h *BookingHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.GetAllBookings(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	utils.WriteJSON(w, http.StatusOK, items)
}

func (h *BookingHandler) Details(w http.ResponseWriter, r *http.Request) {
	h.writeBooking(w, r, h.service.GetBooking)
}

func (h *BookingHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	h.writeBooking(w, r, h.service.CancelBooking)
}

func (h *BookingHandler) writeBooking(w http.ResponseWriter, r *http.Request, getBooking func(context.Context, int) (models.Booking, bool, error)) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		utils.WriteError(w, http.StatusBadRequest, "Invalid booking ID")
		return
	}

	booking, exists, err := getBooking(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if !exists {
		utils.WriteError(w, http.StatusNotFound, "Booking not found")
		return
	}
	utils.WriteJSON(w, http.StatusOK, booking)
}

// Handler - 5: Booking
func (h *BookingHandler) Create(w http.ResponseWriter, r *http.Request) {

	//limit the size of the incoming request body to 1 MB
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	//create a variable to store incoming data
	var booking models.BookingRequest

	//create a json decoder
	decoder := json.NewDecoder(r.Body)

	//reject fields that are not present in the struct
	decoder.DisallowUnknownFields()

	//decode the incoming json request body
	//and populate the decoded data into the struct
	err := decoder.Decode(&booking)

	if err != nil {
		var sizeError *http.MaxBytesError

		if errors.As(err, &sizeError) {
			utils.WriteError(w, http.StatusRequestEntityTooLarge,
				"Request body is too large")
			return
		}

		utils.WriteError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	//check if the request contains any additional json data
	err = decoder.Decode(new(any))

	if err != io.EOF {
		var sizeError *http.MaxBytesError

		if errors.As(err, &sizeError) {
			utils.WriteError(w, http.StatusRequestEntityTooLarge,
				"Request body is too large")
			return
		}

		utils.WriteError(w, http.StatusBadRequest,
			"Request must contain only one JSON object")
		return
	}

	//validate the decoded booking details
	err = services.ValidateBooking(booking)

	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	//create and store the booking
	newBooking, err := h.service.CreateBooking(r.Context(), booking)

	//handle errors occurring during booking
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrTrainNotFound):
			utils.WriteError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, storage.ErrInvalidClass):
			utils.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, storage.ErrNoSeats):
			utils.WriteError(w, http.StatusConflict, err.Error())
		default:
			utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
		}
		return
	}

	//prepare a response
	response := models.BookingResponse{
		BookingID: newBooking.ID,
		Status:    newBooking.Status,
		Message:   "Booking Created Successfully!",
	}

	//send response by encoding into json again
	utils.WriteJSON(w, http.StatusCreated, response)
}
