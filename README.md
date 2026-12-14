# Tatkal booking simulator

Tatkal is a Go API for a fictional railway timetable. The authenticated booking flow uses dated inventory and temporary seat holds. PostgreSQL persists accounts, reservations, bookings, inventory, and successful idempotency responses.

## Run locally in PowerShell

Install the Go version declared in `go.mod`. Run these commands from the project root.

### In-memory mode

```powershell
$env:APP_ENV = 'development'
Remove-Item Env:DATABASE_URL, Env:LOCAL_COMPATIBILITY -ErrorAction SilentlyContinue
go run .
```

The API listens on port 8080 by default. Memory state and tokens reset when the process stops.

### React booking website

With the Go server running, open a second PowerShell terminal at the project root.

```powershell
Set-Location frontend
npm.cmd ci
npm.cmd run dev
```

Open [http://localhost:5173](http://localhost:5173). Search Delhi to Patna or Patna to Delhi for today's date in India. Pick an available class, create an account, enter a passenger name, and confirm the seat hold. Use **My bookings** to view or cancel the ticket. These actions use your running Go API.

Vite proxies `/api/v1` to `http://127.0.0.1:8080`. Set `API_PROXY_TARGET` before starting Vite if the Go server is on another port. To build static files, run `npm.cmd run build` inside `frontend`. Serve `frontend/dist` with `/api/v1` on the same origin, or set `VITE_API_BASE_URL` at build time to the API origin and add the frontend origin to the backend's `CORS_ORIGINS`.

<details>
<summary>Railway image credit and generation prompt</summary>

The hero image at `frontend/public/rail-journey.png` was created with built-in ImageGen.

> Wide landscape editorial rail photography for a railway booking simulator website. A real-looking cream and burgundy Indian electric passenger locomotive pulling red coaches on steel tracks through green wooded hills, viewed from slightly above and from the front, locomotive on the right side approaching the camera, coaches bending away behind it. Warm late afternoon sunlight, hazy distant hills, earthy subdued colors, crisp photographic detail. Keep the far left mostly quiet shaded vegetation and track background for text overlay. No text, logos, watermark, graphics, or interface.

</details>

### PostgreSQL mode

```powershell
docker compose up -d --wait
$env:APP_ENV = 'development'
$env:DATABASE_URL = 'postgres://tatkal:tatkal_local@localhost:5432/tatkal?sslmode=disable'
$secretBytes = [byte[]]::new(32)
$rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($secretBytes) } finally { $rng.Dispose() }
$env:AUTH_SECRET = [Convert]::ToBase64String($secretBytes)
$env:CORS_ORIGINS = 'http://localhost:5173'
go run .
```

Generate the secret once per database deployment. Keep it private and reuse it on every API instance and restart if existing tokens should remain valid. Rotating the secret invalidates existing tokens. The Compose credentials and disabled TLS are for local development. Use HTTPS for the API and an appropriate PostgreSQL TLS configuration outside local development.

### Deploy a free demo

1. Create a project on Neon’s Free plan. From **Connect**, copy the direct PostgreSQL connection URL and use a role that can create tables in the database. In that URL, set `sslmode=verify-full` and remove `channel_binding=require` if present. The current Go driver supports TLS hostname verification but does not recognize the channel-binding option. The app applies its migrations on startup.
2. On Render, create a **Free Web Service** from this GitHub repository on branch `main`. Use the **Go** runtime, leave **Root Directory** blank, set **Build Command** to `go build -o tatkal .`, **Start Command** to `./tatkal`, and **Health Check Path** to `/readyz`. Use the Go version in `go.mod`. Leave `PORT` to Render.
3. Add `APP_ENV=production`, `DATABASE_URL` from Neon, and `AUTH_SECRET` generated with the PowerShell snippet above to the web service’s environment. Keep the database URL and signing secret in the backend dashboard.
4. Create a Render **Static Site** from the same repository and branch. Set **Root Directory** to `frontend`, **Build Command** to `npm ci && npm run build`, and **Publish Directory** to `dist`. Set `NODE_VERSION=24.24.0` and `VITE_API_BASE_URL` to the backend HTTPS origin, without `/api/v1`.
5. Add the static site’s HTTPS origin to the web service’s `CORS_ORIGINS` without a trailing slash. Redeploy the backend, check its `/readyz` endpoint, then register, book, and cancel a demo ticket from the static site. Try Delhi to Patna for today in Kolkata.

Render’s free API sleeps after 15 idle minutes. The first request after sleep may take about a minute. Neon’s free database has storage and compute quotas. The expiry worker queries the database while the API is awake, so monitor Neon’s compute usage. The demo timetable covers 14 days from the first migration and has to be extended when it runs out. [Render free-tier limits](https://render.com/docs/free) · [Neon Free plan limits](https://neon.com/docs/introduction/plans)

The PostgreSQL pool is checked at startup. Embedded migrations run in numeric order inside a transaction protected by a PostgreSQL advisory lock. Migration `001_initial.sql` is the existing legacy schema. Migration `002_reservations.sql` adds accounts, departures, dated inventory, holds, and idempotency records. The latter seeds dated services once. Restarting the API keeps seat counts and history. The Compose volume persists after `docker compose down`.

| Variable | Default | Accepted values or behavior |
| --- | --- | --- |
| `PORT` | `8080` | Integer from 1 through 65535 |
| `APP_ENV` | `development` | `development` or `production`. Production requires PostgreSQL and a signing secret and rejects compatibility mode. |
| `DATABASE_URL` | Unset | PostgreSQL URL with a host and database. An unset or empty value selects memory mode. |
| `AUTH_SECRET` | Unset | Required in PostgreSQL mode. Set to standard base64 encoding at least 32 cryptographically random bytes. Memory mode uses a new process-local key. |
| `AUTH_TOKEN_TTL` | `1h` | Go duration from `1m` through `24h` |
| `HOLD_DURATION` | `5m` | Go duration from `1s` through `30m` |
| `TATKAL_OPEN_TIME` | `10:00` | 24-hour `HH:MM` in Asia/Kolkata |
| `CORS_ORIGINS` | Unset | Comma-separated exact origins such as `http://localhost:5173`, without paths. Unset permits no browser cross-origin access. |
| `LOCAL_COMPATIBILITY` | `false` | Set to `true` to enable the unauthenticated legacy exercises on loopback in development. |

Use the same booking-window and hold settings on all API instances. CORS preflights support `Authorization`, `Content-Type`, and `Idempotency-Key`. Responses include `X-Request-ID`, which browsers can read from allowed origins.

### Legacy compatibility mode

```powershell
$env:APP_ENV = 'development'
$env:LOCAL_COMPATIBILITY = 'true'
go run .
```

The server binds to `127.0.0.1` in this mode. On both booking path forms, requests without an Authorization header use the legacy exercise API. POST accepts a booking without a travel date and immediately reserves a legacy seat. GET and DELETE can see only ownerless legacy bookings. Bearer requests continue to use the authenticated API. Remove `LOCAL_COMPATIBILITY` to return to secure mode.

Legacy PostgreSQL bookings keep their IDs, statuses, passenger information, and inventory effects. The database records their owner and travel date as NULL. User-scoped responses never include those rows, and registration cannot claim them. The catalog `seats` maps are legacy availability. Use train search for dated availability.

## API reference

Send JSON using `Content-Type: application/json`. New JSON write endpoints accept one object up to 16 KiB and reject unknown fields. Confirmation, release, and authenticated cancellation use empty bodies. Send `Authorization: Bearer <access_token>` where required. The server derives ownership from the token.

| Method | Path | Auth | Success |
| --- | --- | --- | --- |
| GET | `/` | Public | 200 plain-text welcome |
| GET | `/health` | Public | 200 `{"message":"Train Search Service is running"}` |
| GET | `/livez` | Public | 200 `{"status":"live"}` |
| GET | `/readyz` | Public | 200 `{"status":"ready"}` or 503 if storage is unavailable |
| POST | `/api/v1/auth/register` | Public | 201 account |
| POST | `/api/v1/auth/login` | Public | 200 bearer token and account |
| GET | `/api/v1/trains` | Public | 200 catalog array |
| GET | `/api/v1/trains/{id}` | Public | 200 catalog train |
| GET | `/api/v1/trains/search` | Public | 200 dated inventory array |
| POST | `/api/v1/holds` | Bearer | 201 hold |
| GET | `/api/v1/holds/{id}` | Bearer | 200 current hold |
| POST | `/api/v1/holds/{id}/confirm` | Bearer | 200 booking |
| DELETE | `/api/v1/holds/{id}` | Bearer | 200 released or expired hold |
| GET | `/api/v1/bookings` | Bearer | 200 caller’s booking array, including cancellations |
| GET | `/api/v1/bookings/{id}` | Bearer | 200 caller’s booking |
| DELETE | `/api/v1/bookings/{id}` | Bearer | 200 cancelled booking, including on retries |
| POST | `/api/v1/bookings` | Compatibility mode only, without bearer | 201 direct legacy booking |

Train and booking paths also accept the unprefixed forms, such as `/trains/search` and `/bookings/1001`. Auth and hold paths are versioned. IDs are positive integers. Lists with no matches return `[]`.

### Register and sign in

Register and login take the same body. Emails are trimmed and lowercased. Passwords are 12–128 bytes and are stored as salted PBKDF2-SHA256 hashes using Go’s cryptography library.

```json
{"email":"asha@example.test","password":"local-demo-password"}
```

Registration response:

```json
{"id":1,"email":"asha@example.test"}
```

Login response:

```json
{"access_token":"<token>","token_type":"Bearer","expires_at":"2026-12-14T12:00:00Z","account":{"id":1,"email":"asha@example.test"}}
```

### Discover dated services

`GET /api/v1/trains/search?source=Delhi&destination=Patna&travel_date=2026-12-14&class=SL`

`travel_date` uses `YYYY-MM-DD`. Stations are uppercased and whitespace is collapsed. Class is optional and uppercased. Supported class codes are `SL`, `3A`, `2A`, and `1A`. The seeded timetable offers the first three classes. Results sort by train number and class.

```json
[{"train_number":"12801","train_name":"Purushottam Express","source":"DELHI","destination":"PATNA","travel_date":"2026-12-14","class":"SL","capacity":5,"available_seats":5,"opens_at":"2026-12-13T10:00:00+05:30","closes_at":"2026-12-15T00:00:00+05:30","booking_open":true}]
```

The fictional schedule has daily Delhi → Patna service on train 12801 and Patna → Delhi service on 12802. The respective SL/3A/2A capacities are 5/3/2 and 10/5/3. The dataset covers the Kolkata start date and the next 13 dates. In PostgreSQL the start date is the day migration 002 first ran. In memory it is the server’s startup date. Add later dates through a deliberate data migration if the PostgreSQL demo schedule runs out. Search performs no seeding.

Booking opens at `TATKAL_OPEN_TIME` on the day before travel and closes at midnight at the end of the travel date, Kolkata time. The server enforces this simulated policy. Each hold expires at the earlier of its configured duration or the closing time. A hold is expired at its exact deadline. Reads and new reservations account for expired holds even when the cleanup worker has yet to process them.

### Hold, confirm and cancel

Create a hold with `POST /api/v1/holds` and an optional `Idempotency-Key`.

```json
{"passenger_name":"Asha","train_number":"12801","source":"Delhi","destination":"Patna","travel_date":"2026-12-14","class":"SL"}
```

```json
{"id":1,"passenger_name":"Asha","train_number":"12801","source":"DELHI","destination":"PATNA","travel_date":"2026-12-14","class":"SL","status":"HELD","expires_at":"2026-12-14T08:05:00Z"}
```

A hold starts as `HELD`. GET can subsequently report `RELEASED`, `EXPIRED`, or `CONFIRMED`. A confirmed hold includes `booking_id` and remains confirmed even if its booking is cancelled. Release is safe to retry and returns the hold’s terminal state. Releasing a confirmed hold returns 409.

Confirm through `POST /api/v1/holds/1/confirm` with an empty body and an optional `Idempotency-Key`. This creates a booking using the existing reservation. The same booking shape is used in booking GET and DELETE responses.

```json
{"id":1001,"passenger_name":"Asha","train_number":"12801","source":"DELHI","destination":"PATNA","class":"SL","status":"CONFIRMED","travel_date":"2026-12-14"}
```

Cancelling through `DELETE /api/v1/bookings/1001` returns that booking with `"status":"CANCELLED"` and returns the seat exactly once. Repeated confirmation always refers to the same booking. An unkeyed confirmation retry returns the current booking state. A retry with a previously successful key returns that key’s original response.

For the local legacy exercise, send the same passenger, train, station, and class fields without `travel_date` to `POST /bookings`. It accepts one JSON object up to 1 MiB and returns:

```json
{"booking_id":1001,"status":"CONFIRMED","message":"Booking Created Successfully!"}
```

### Idempotency and errors

Choose one unique key per intended hold or confirmation, such as a UUID, and reuse it for retries of that action. Send 1–128 visible ASCII characters with no commas. Keys are scoped by account and operation. Hold inputs are compared after normalization. Confirmation input is the hold ID. A successful keyed retry returns the original status and response, including when a hold has since expired. Fetch the hold or booking to read its current state. A different valid input with the same key returns 409. Failed requests are eligible for retry. Successful keys have no automatic expiry and remain for the lifetime of the PostgreSQL data or the memory process.

Errors use `{"error":"message"}`.

| Status | Meaning |
| --- | --- |
| 400 | Malformed input, ID, JSON, or idempotency header |
| 401 | Missing, invalid, or expired bearer token, or invalid login credentials |
| 403 | Cross-origin preflight from an origin outside the allowlist |
| 404 | Missing train, departure, or caller-owned resource. An inaccessible record also returns 404. |
| 405 | Unsupported method, including authenticated direct booking |
| 409 | Sold out, booking window closed, hold state conflict, duplicate email, or conflicting key reuse |
| 410 | Attempt to confirm an expired hold |
| 413 | Request body exceeds the route limit |
| 500 | Unexpected storage or server error |
| 503 | Readiness storage check failed |
| 504 | Request deadline exceeded during an API operation |

## Frontend flow and manual verification

Register once and log in, then search for the local Kolkata travel date. Offer hold creation only when `booking_open` is true and seats are available. Treat the hold response as the server’s decision, show its deadline, and confirm or release it. Fetch the authenticated booking list for history and use the booking’s ID to cancel. Refresh the dated search after a state change. Start a new hold with a new key after expiry.

```powershell
$base = 'http://localhost:8080/api/v1'
$credentials = @{ email = 'asha@example.test'; password = 'local-demo-password' } | ConvertTo-Json
Invoke-RestMethod "$base/auth/register" -Method Post -ContentType 'application/json' -Body $credentials
$session = Invoke-RestMethod "$base/auth/login" -Method Post -ContentType 'application/json' -Body $credentials
$auth = @{ Authorization = "Bearer $($session.access_token)" }
$day = [TimeZoneInfo]::ConvertTimeBySystemTimeZoneId([DateTimeOffset]::UtcNow, 'India Standard Time').ToString('yyyy-MM-dd')
Invoke-RestMethod "$base/trains/search?source=Delhi&destination=Patna&travel_date=$day&class=SL"
$holdBody = @{ passenger_name = 'Asha'; train_number = '12801'; source = 'Delhi'; destination = 'Patna'; travel_date = $day; class = 'SL' } | ConvertTo-Json
$holdHeaders = $auth + @{ 'Idempotency-Key' = [guid]::NewGuid().ToString() }
$hold = Invoke-RestMethod "$base/holds" -Method Post -Headers $holdHeaders -ContentType 'application/json' -Body $holdBody
Invoke-RestMethod "$base/holds/$($hold.id)" -Headers $auth
$confirmHeaders = $auth + @{ 'Idempotency-Key' = [guid]::NewGuid().ToString() }
$booking = Invoke-RestMethod "$base/holds/$($hold.id)/confirm" -Method Post -Headers $confirmHeaders
Invoke-RestMethod "$base/bookings" -Headers $auth
Invoke-RestMethod "$base/bookings/$($booking.id)" -Method Delete -Headers $auth
```

- Reserve all but one dated seat. Race two clients for the last seat with different keys. Expect one 201 and one 409. Repeat against independent API instances sharing one PostgreSQL database.
- Use a short `HOLD_DURATION`. Race confirmation against the expiry time. Expect one booking if confirmation wins, or 410 and restored availability if expiry wins. Retry cancellation or release and check that availability increases once.
- Send concurrent identical requests with one key. Expect one hold or booking ID and equivalent successful responses. Change the valid input while keeping the key and expect 409.
- Register a second account. Try both booking aliases and the hold endpoints with the first account’s IDs. Expect 404 and no records from the first account in the second account’s list. Check that an unauthenticated booking list returns 401 with compatibility mode off.
- In PostgreSQL mode, keep the same signing secret and restart the API. Recheck account login, bookings, availability, and the response to a previously successful key. Leave the database volume intact.

Existing backend checks for you to run:

```powershell
go build ./...
go vet ./...
go test ./...
go test ./internal/routes -run '^TestConcurrentBookingsDoNotOversell$' -count=50
go test -race ./internal/...
$env:TEST_DATABASE_URL = 'postgres://tatkal:tatkal_local@localhost:5432/tatkal?sslmode=disable'
go test ./internal/routes -run '^TestPostgresConcurrencyAndPersistence$' -count=1 -v
Remove-Item Env:TEST_DATABASE_URL
```

The existing route tests cover the legacy exercise flow using the in-process legacy router. The existing PostgreSQL integration test requires permission to create a temporary schema. Use the manual checklist above for the authenticated dated flow.
