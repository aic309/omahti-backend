# OmahTI Backend API

A RESTful API in Go with PostgreSQL, JWT authentication and role-based authorisation.

Submission for the **OmahTI Backend Open Recruitment 2026** assignment.

**Live API:** https://omahti-backend.onrender.com
**Health check:** https://omahti-backend.onrender.com/api/health

```bash
curl https://omahti-backend.onrender.com/api/health
```

Hosted on Render's free tier, so the first request after a quiet period takes
about 50 seconds while the service wakes up. Every request after that is fast.

## What the assignment asked for, and where it is

| Requirement | Where |
| --- | --- |
| RESTful API in Go | `cmd/api`, `internal/handler` -- standard library `net/http`, no framework |
| Uses a DBMS | PostgreSQL through [pgx](https://github.com/jackc/pgx); schema in `internal/database/migrations` |
| Authentication | JWT bearer tokens, bcrypt passwords -- `internal/auth` |
| Security (anti SQL injection etc.) | parameterised SQL, role checks, hidden password hash, body size limit, CORS allow list -- see [Security](#security) |
| Testing | `go test ./...` -- 51 test cases |
| API documentation | this file, plus a Postman collection in [`docs/`](docs/) |
| Deployment | Live at https://omahti-backend.onrender.com (`Dockerfile` + `render.yaml`) |

Four dependencies, on purpose: `pgx` (PostgreSQL), `golang-jwt` (tokens),
`x/crypto` (bcrypt), `godotenv` (reading `.env` locally).

## Running it

```bash
# 1. You need Go 1.27+ and PostgreSQL running

# 2. Create the databases (the second is only for the tests)
make db-create

# 3. Configure
cp .env.example .env
#    edit DATABASE_URL, and generate a secret with:
#    openssl rand -base64 48

# 4. Start it. The schema is created automatically on the first run.
make run

# 5. Check
curl localhost:8080/api/health
```

```
make help     show every command
make run      start the API
make test     run the tests
make check    format, vet and test
make build    compile to bin/api
make db-reset drop and recreate the local databases
```

## Project structure

```
cmd/api/main.go                  read settings, open the database, migrate, serve
internal/
  config/                        environment variables -> Config struct
  models/                        plain structs matching the tables; no logic
  auth/                          bcrypt passwords, JWT issue and verify
  database/                      connection pool, migration runner
    migrations/001_init.sql      the schema, embedded into the binary
  repository/                    the only SQL in the project
  middleware/                    token check, role check, CORS
  handler/                       decode, validate, reply; routes.go lists every endpoint
docs/                            Postman collection
Dockerfile                       deployment image
```

### How a request flows

```
request
  │
  ├─ CORS                is this website allowed to call us?       middleware/cors.go
  ├─ ServeMux            which endpoint is this?                   handler/routes.go
  ├─ RequireAuth         is the token valid?    -> 401              middleware/auth.go
  ├─ RequireAdmin        is this user an admin? -> 403              middleware/auth.go
  ├─ Handler             check the fields, call the repository     handler/*.go
  ├─ Repository          run the SQL                               repository/*.go
  └─ PostgreSQL
```

Two rules keep the layers honest:

- **a handler never writes SQL** -- it calls a repository method
- **a repository never touches HTTP** -- it takes values and returns structs

So all the SQL sits in one package, which makes it easy to audit for injection,
and all the status codes sit in another, which makes the API's behaviour easy to
check.

## Database

```sql
users (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT NOT NULL,
    email         TEXT NOT NULL UNIQUE,     -- stored lowercased
    password_hash TEXT NOT NULL,            -- bcrypt, never returned by the API
    role          TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user','admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
)
```

Two rules are enforced by the database itself, not only by the Go code, so a bug
in the application cannot get around them: `UNIQUE` on the email and the `CHECK`
on the role.

Migrations are plain `.sql` files, embedded in the binary and applied on
startup, each inside a transaction and recorded in `schema_migrations` so it runs
exactly once. Adding `002_something.sql` is all it takes to extend the schema.

## Endpoints

Base URL: `https://omahti-backend.onrender.com` (or `http://localhost:8080`
when running it yourself). 🔒 needs a token, 👑 needs the admin role.

| Method | Path | Access | What it does |
| --- | --- | --- | --- |
| `GET` | `/api/health` | public | Service and database status |
| `POST` | `/api/auth/register` | public | Create an account |
| `POST` | `/api/auth/login` | public | Get a token |
| `GET` | `/api/me` | 🔒 | The account behind the token |
| `GET` | `/api/admin/users` | 🔒 👑 | List users, paginated |
| `PATCH` | `/api/admin/users/{id}/role` | 🔒 👑 | Change someone's role |

Errors always look the same, so a client has one shape to handle:

```json
{ "error": "email or password is wrong" }
```

| Status | When |
| --- | --- |
| `400` | a field is missing or invalid, or the JSON is broken |
| `401` | no token, a bad token, or wrong login details |
| `403` | valid token, but your role is not allowed |
| `404` | no such endpoint, or no such user |
| `409` | the email is already registered |
| `413` | request body over 1 MB |
| `500` | something broke on our side (details are logged, never sent) |

### `POST /api/auth/register`

```bash
curl -X POST localhost:8080/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Budi Santoso",
    "email": "budi@example.com",
    "password": "supersecret123"
  }'
```

| Field | Rules |
| --- | --- |
| `name` | required, 2-100 characters |
| `email` | required, valid address, max 255; trimmed and lowercased |
| `password` | required, 8-72 characters (72 is bcrypt's limit) |

`201 Created`:

```json
{
  "message": "registration successful",
  "user": {
    "id": 1,
    "name": "Budi Santoso",
    "email": "budi@example.com",
    "role": "user",
    "created_at": "2026-11-20T19:38:02.1174+07:00",
    "updated_at": "2026-11-20T19:38:02.1174+07:00"
  }
}
```

Everyone is created as `"user"`. Sending `"role": "admin"` in the body changes
nothing -- the handler ignores it.

### `POST /api/auth/login`

```bash
curl -X POST localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{ "email": "budi@example.com", "password": "supersecret123" }'
```

`200 OK`:

```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "expires_at": "2026-11-21T19:38:02+07:00",
  "user": { "id": 1, "name": "Budi Santoso", "email": "budi@example.com", "role": "user" }
}
```

Send it as a header on the protected endpoints:

```
Authorization: Bearer <token>
```

A wrong password and an unknown email give the identical `401`, so this endpoint
cannot be used to find out which emails are registered.

### `GET /api/me`

```bash
curl localhost:8080/api/me -H "Authorization: Bearer <token>"
```

### `GET /api/admin/users`

```bash
curl "localhost:8080/api/admin/users?page=1&per_page=20" \
  -H "Authorization: Bearer <admin token>"
```

```json
{ "users": [ ... ], "page": 1, "per_page": 20, "total": 42 }
```

`per_page` is capped at 100, so nobody can ask for the whole table at once.

### `PATCH /api/admin/users/{id}/role`

```bash
curl -X PATCH localhost:8080/api/admin/users/2/role \
  -H "Authorization: Bearer <admin token>" \
  -H 'Content-Type: application/json' \
  -d '{ "role": "admin" }'
```

The role must be `"user"` or `"admin"`. An admin cannot remove their own admin
role, which would otherwise risk leaving nobody able to administer the system.

### Making the first admin

Nobody can register as an admin, so the first one is promoted by hand:

```sql
UPDATE users SET role = 'admin' WHERE email = 'you@example.com';
```

Then log in again: the role travels inside the token, so an older token still
says `user`.

## Security

**SQL injection.** Every query uses placeholders (`$1`, `$2`) and the values go
to PostgreSQL separately from the query text, so input is always data and never
code. Nothing is concatenated into SQL anywhere. All of it lives in
`internal/repository`, so this is checkable by reading one package. A test
registers a user named `Budi'); DROP TABLE users; --` and confirms the name is
stored literally and the table survives.

**Passwords.** bcrypt, which salts every hash -- so two identical passwords get
different hashes -- and is deliberately slow to compute. The field is tagged
`json:"-"`, so the hash cannot appear in a reply even if a handler returns the
whole struct by mistake.

**Tokens.** HS256 JWTs. The verifier pins the accepted algorithm, so the classic
forgery of a token saying `"alg": "none"` is rejected instead of trusted. An
issuer and an expiry are both required. There is a test for each of: tampered
signature, token signed with a different secret, expired token, `alg: none`, and
a token with no signature at all.

**Authorisation is separate from authentication.** `RequireAuth` proves who you
are (401 if it fails). `RequireAdmin` decides whether you may (403 if it fails).
A logged-in ordinary user hitting an admin endpoint gets a 403, not a 404 or a
500.

**No self-promotion.** The role is set by the server at registration, never read
from the request body, so adding `"role": "admin"` to the JSON does nothing.
There is a test for exactly this.

**Account enumeration.** Login answers identically for an unknown email and for
a wrong password.

**Other.** Request bodies capped at 1 MB; CORS is an explicit allow list with no
wildcard; internal errors are logged server-side and answered with a plain
`500`, so no database details or file paths ever reach the client; the HTTP
server sets read, write and idle timeouts so a slow client cannot tie up
connections; shutdown is graceful, so a deploy does not cut off requests that are
mid-flight.

## Tests

```bash
make test
```

51 test cases, in two groups:

- **`internal/auth`** -- unit tests: bcrypt hashing and salting, the 72-byte
  limit, and every way a token can be invalid.
- **`internal/handler`** -- the real router against a real PostgreSQL database,
  with requests sent through `httptest`: registration and each validation rule,
  duplicate emails (including a different capitalisation), login, `/api/me`, the
  401-versus-403 distinction on the admin endpoints, role changes, the injection
  attempt, the JSON 404, and the CORS allow list.

The handler tests use a real database rather than a fake one because what is
worth testing here -- the `UNIQUE` email rule, the role `CHECK`, whether an
injection attempt is treated as data -- only exists in PostgreSQL. They need
`TEST_DATABASE_URL` and skip without it, so `go test ./...` still works on a
fresh clone.

## Postman

Import [`docs/omahti-backend.postman_collection.json`](docs/omahti-backend.postman_collection.json).

Set `base_url`, then run **Register** followed by **Login** -- the token is saved
into a collection variable, so the protected requests work with no copying.
Every request has tests attached, so **Run Collection** exercises the whole API
at once. The failure cases are included too: duplicate email, bad input, wrong
password, unknown email, an injection attempt and a forged token.

## Deployment

Deployed at **https://omahti-backend.onrender.com**, from `render.yaml`:
pushing to `main` rebuilds and redeploys automatically, and the SQL migrations
run on startup, so no separate deploy step is needed.

Any platform that runs a container or a Go binary works. The binary needs only
these environment variables:

```
DATABASE_URL     required
JWT_SECRET       required, 32+ characters
PORT             defaults to 8080
TOKEN_TTL        defaults to 24h
BCRYPT_COST      defaults to 10
CORS_ALLOWED_ORIGINS
```

Migrations run on startup, so a fresh database needs no extra step, and
`/api/health` is ready to serve as the platform's health check.

```bash
docker build -t omahti-backend .
docker run -p 8080:8080 --env-file .env omahti-backend
```
