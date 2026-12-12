package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/eklavyakiit/tatkal/internal/handlers"
	"github.com/eklavyakiit/tatkal/internal/routes"
	"github.com/eklavyakiit/tatkal/internal/services"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

func main() {
	store := storage.NewMemoryStore()
	service := services.NewBookingService(store)
	booking := handlers.NewBookingHandler(service)
	router := routes.NewRouter(booking)

	//start the http server
	fmt.Println("Server is running on port 8080...")
	log.Fatal(http.ListenAndServe(":8080", router))
}
