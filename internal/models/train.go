package models

// represents a train and its seat availability
type Train struct {
	TrainNumber string         `json:"train_number"`
	TrainName   string         `json:"train_name"`
	Seats       map[string]int `json:"seats"`
}
