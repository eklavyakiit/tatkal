package handlers

import (
	"fmt"
	"net/http"
	"strings"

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

// Handler - 3: Train Search
func TrainsHandler(w http.ResponseWriter, r *http.Request) {

	//extract query parameters from the url
	source := r.URL.Query().Get("source")
	destination := r.URL.Query().Get("destination")

	//validate the query parameters
	if strings.TrimSpace(source) == "" ||
		strings.TrimSpace(destination) == "" {

		utils.WriteError(w, http.StatusBadRequest,
			"Source and destination are required")
		return
	}

	fmt.Fprintf(w, "Searching trains from %s to %s",
		source, destination)
}

// Handler - 4: Train Details
func TrainDetailsHandler(w http.ResponseWriter, r *http.Request) {

	//extract path parameter from the url
	id := r.PathValue("id")

	fmt.Fprintf(w, "Requested Train ID: %s", id)
}
