package models

const (
	BookingConfirmed = "CONFIRMED"
	BookingCancelled = "CANCELLED"
)

// coming from client
type BookingRequest struct {
	PassengerName string `json:"passenger_name"`
	TrainNumber   string `json:"train_number"`
	Source        string `json:"source"`
	Destination   string `json:"destination"`
	Class         string `json:"class"`
}

// sent to client
type BookingResponse struct {
	BookingID int    `json:"booking_id"`
	Status    string `json:"status"`
	Message   string `json:"message"`
}

// stored in server memory
type Booking struct {
	ID            int    `json:"id"`
	PassengerName string `json:"passenger_name"`
	TrainNumber   string `json:"train_number"`
	Source        string `json:"source"`
	Destination   string `json:"destination"`
	Class         string `json:"class"`
	Status        string `json:"status"`
	TravelDate    string `json:"travel_date,omitempty"`
	OwnerID       int64  `json:"-"`
}
