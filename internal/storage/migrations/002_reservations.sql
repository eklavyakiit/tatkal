CREATE TABLE accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (email <> '' AND email = lower(btrim(email))),
    password_hash text NOT NULL
);

CREATE TABLE departures (
    train_number text NOT NULL REFERENCES trains(train_number),
    travel_date date NOT NULL,
    source text NOT NULL,
    destination text NOT NULL CHECK (destination <> source),
    PRIMARY KEY (train_number, travel_date)
);
CREATE INDEX departures_search_idx ON departures (source, destination, travel_date, train_number);

CREATE TABLE dated_inventory (
    train_number text NOT NULL,
    travel_date date NOT NULL,
    class text NOT NULL,
    capacity integer NOT NULL CHECK (capacity >= 0),
    available_seats integer NOT NULL CHECK (available_seats BETWEEN 0 AND capacity),
    PRIMARY KEY (train_number, travel_date, class),
    FOREIGN KEY (train_number, travel_date) REFERENCES departures (train_number, travel_date)
);

ALTER TABLE bookings
    DROP CONSTRAINT bookings_train_number_class_fkey,
    ADD COLUMN owner_id bigint REFERENCES accounts(id),
    ADD COLUMN travel_date date,
    ADD COLUMN legacy_train_number text GENERATED ALWAYS AS
        (CASE WHEN travel_date IS NULL THEN train_number END) STORED,
    ADD CONSTRAINT bookings_ownership_date_check CHECK ((owner_id IS NULL) = (travel_date IS NULL)),
    ADD CONSTRAINT bookings_legacy_inventory_fk FOREIGN KEY (legacy_train_number, class)
        REFERENCES seat_inventory (train_number, class),
    ADD CONSTRAINT bookings_dated_inventory_fk FOREIGN KEY (train_number, travel_date, class)
        REFERENCES dated_inventory (train_number, travel_date, class),
    ADD CONSTRAINT bookings_id_owner_unique UNIQUE (id, owner_id);
CREATE INDEX bookings_owner_idx ON bookings (owner_id, id);

CREATE TABLE holds (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id bigint NOT NULL REFERENCES accounts(id),
    passenger_name text NOT NULL,
    train_number text NOT NULL,
    travel_date date NOT NULL,
    source text NOT NULL,
    destination text NOT NULL,
    class text NOT NULL,
    status text NOT NULL CHECK (status IN ('HELD', 'CONFIRMED', 'RELEASED', 'EXPIRED')),
    expires_at timestamptz NOT NULL,
    booking_id bigint UNIQUE,
    CHECK ((status = 'CONFIRMED') = (booking_id IS NOT NULL)),
    FOREIGN KEY (train_number, travel_date, class) REFERENCES dated_inventory (train_number, travel_date, class),
    FOREIGN KEY (booking_id, owner_id) REFERENCES bookings (id, owner_id)
);
CREATE INDEX holds_expiry_idx ON holds (expires_at, id) WHERE status = 'HELD';
CREATE INDEX holds_inventory_expiry_idx ON holds (train_number, travel_date, class, expires_at) WHERE status = 'HELD';

CREATE TABLE idempotency_records (
    owner_id bigint NOT NULL REFERENCES accounts(id),
    operation text NOT NULL CHECK (operation IN ('create_hold', 'confirm_hold')),
    request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    fingerprint text NOT NULL CHECK (length(fingerprint) = 64),
    response jsonb NOT NULL,
    PRIMARY KEY (owner_id, operation, request_key)
);

-- seed a finite demo schedule relative to the day this migration is first applied
INSERT INTO departures (train_number, travel_date, source, destination)
SELECT service.train_number, (CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Kolkata')::date + day_offset,
       service.source, service.destination
FROM (VALUES ('12801', 'DELHI', 'PATNA'), ('12802', 'PATNA', 'DELHI'))
     AS service(train_number, source, destination)
CROSS JOIN generate_series(0, 13) AS days(day_offset);

INSERT INTO dated_inventory (train_number, travel_date, class, capacity, available_seats)
SELECT d.train_number, d.travel_date, demo.class, demo.capacity, demo.capacity
FROM departures d
JOIN (VALUES ('12801', 'SL', 5), ('12801', '3A', 3), ('12801', '2A', 2),
             ('12802', 'SL', 10), ('12802', '3A', 5), ('12802', '2A', 3))
     AS demo(train_number, class, capacity) ON demo.train_number = d.train_number;
