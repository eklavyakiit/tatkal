package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/utils"
)

// Handler - 1: Home
func HomeHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Welcome to Tatkal Home Page!")
}

// Handler - 2: Health Check
func HealthHandler(w http.ResponseWriter, r *http.Request) {

	response := map[string]string{
		"message": "Train Search Service is running",
	}

	utils.WriteJSON(w, http.StatusOK, response)
}

type TrainHandler struct{ service *services.TrainService }

func NewTrainHandler(service *services.TrainService) *TrainHandler {
	return &TrainHandler{service: service}
}

func (h *TrainHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.GetAllTrains(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	utils.WriteJSON(w, http.StatusOK, items)
}

// Handler - 4: Train Details
func (h *TrainHandler) Details(w http.ResponseWriter, r *http.Request) {
	//extract path parameter from the url
	id := r.PathValue("id")
	if id == "" || strings.Contains(id, "/") || strings.IndexFunc(id, unicode.IsSpace) >= 0 {
		utils.WriteError(w, http.StatusBadRequest, "Invalid train number")
		return
	}

	train, exists, err := h.service.GetTrain(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if !exists {
		utils.WriteError(w, http.StatusNotFound, "Train not found")
		return
	}
	utils.WriteJSON(w, http.StatusOK, train)
}
