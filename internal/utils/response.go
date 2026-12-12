package utils

import (
	"encoding/json"
	"log"
	"net/http"
)

// sent to client when an error occurs
type ErrorResponse struct {
	Error string `json:"error"`
}

// send json response to the client
func WriteJSON(w http.ResponseWriter, status int, data any) {

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	err := json.NewEncoder(w).Encode(data)

	if err != nil {
		log.Println("Failed to encode response:", err)
	}
}

// send error response to the client
func WriteError(w http.ResponseWriter, status int, message string) {

	response := ErrorResponse{
		Error: message,
	}

	WriteJSON(w, status, response)
}
