CREATE TABLE trains (
    train_number text PRIMARY KEY,
    train_name text NOT NULL
);

CREATE TABLE seat_inventory (
    train_number text NOT NULL REFERENCES trains(train_number),
    class text NOT NULL,
    total_seats integer NOT NULL CHECK (total_seats >= 0),
    available_seats integer NOT NULL CHECK (available_seats BETWEEN 0 AND total_seats),
    PRIMARY KEY (train_number, class)
);

CREATE TABLE bookings (
    id bigint GENERATED ALWAYS AS IDENTITY (START WITH 1001) PRIMARY KEY,
    passenger_name text NOT NULL,
    train_number text NOT NULL,
    source text NOT NULL,
    destination text NOT NULL,
    class text NOT NULL,
    status text NOT NULL CHECK (status IN ('CONFIRMED', 'CANCELLED')),
    FOREIGN KEY (train_number, class) REFERENCES seat_inventory(train_number, class)
);

INSERT INTO trains VALUES
    ('12801', 'Purushottam Express'),
    ('12802', 'Purushottam Express');

INSERT INTO seat_inventory VALUES
    ('12801', 'SL', 5, 5), ('12801', '3A', 3, 3), ('12801', '2A', 2, 2),
    ('12802', 'SL', 10, 10), ('12802', '3A', 5, 5), ('12802', '2A', 3, 3);
