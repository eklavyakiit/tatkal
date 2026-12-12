# Tatkal · Part 7.5

Run `go run .` from the project root. The server listens on port 8080.
Bookings and seat counts reset on restart. Booking IDs start at 1001.

| Method | Path | Behavior |
| --- | --- | --- |
| GET | / | Welcome message |
| GET | /health | JSON health message |
| GET | /api/v1/trains?source=Delhi&destination=Patna | Echoes the search |
| GET | /api/v1/trains/12801 | Echoes the train ID |
| POST | /api/v1/bookings | Reserves one seat |

Example booking body

```json
{"passenger_name":"Asha","train_number":"12801","source":"Delhi","destination":"Patna","class":"SL"}
```

Send one JSON object up to 1 MiB. Both trains (12801 and 12802) have SL, 3A and 2A seats.
The validator accepts 1A, but neither train offers it.

The router connects HTTP handlers to the booking service. The memory store holds
one lock while checking availability, reserving a seat, assigning an ID and saving the booking.
