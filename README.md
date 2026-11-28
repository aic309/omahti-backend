# OmahTI Backend API

A REST API built with Go and PostgreSQL. People can register and log in, and admins can manage other users' roles.

Made for the OmahTI Backend Open Recruitment 2026 assignment.

**Live API:** https://omahti-backend.onrender.com

```bash
curl https://omahti-backend.onrender.com/api/health
```

It runs on Render's free plan. If nobody has used it for a while, the first request takes about 50 seconds while it wakes up. After that it's fast.

## What's inside

| The assignment asked for | What I did |
| --- | --- |
| A REST API in Go | Plain `net/http`, no web framework |
| A database | PostgreSQL. The table is created automatically when the app starts |
| Authentication | Log in to get a JWT token. Passwords are hashed with bcrypt |
| Security | Safe SQL queries, role checks, size limits, a CORS allow list (details [below](#security)) |
| Testing and API docs | 51 tests, this README, and a Postman collection in [`docs/`](docs/) |
| Deployment | Live on Render |

Only four libraries are used: `pgx` (PostgreSQL), `golang-jwt` (tokens), `x/crypto` (bcrypt) and `godotenv` (reads `.env`).

## Run it yourself

You need Go 1.27+ and PostgreSQL.

```bash
make db-create          # create the databases
cp .env.example .env    # then fill in DATABASE_URL and JWT_SECRET
make run                # start the API on port 8080
```

Make a secret for `JWT_SECRET` with `openssl rand -base64 48`.

Check that it works:

```bash
curl localhost:8080/api/health
```

Other commands: `make test` runs the tests, `make build` builds the app, `make help` lists everything.

## How the code is organised

```
cmd/api/main.go      starts everything
internal/
  config/            reads settings from environment variables
  models/            the data shapes (a User)
  auth/              password hashing and tokens
  database/          database connection and migrations
  repository/        all the SQL lives here
  middleware/        token check, admin check, CORS
  handler/           the endpoints (routes.go lists all of them)
docs/                Postman collection
```

This is what happens to a request:

```
request
  → CORS          is this website allowed to call us?
  → router        which endpoint is this?
  → RequireAuth   is the token valid?        (if not: 401)
  → RequireAdmin  is this user an admin?     (if not: 403)
  → handler       check the input, ask the repository
  → repository    run the SQL
  → PostgreSQL
```

There are two simple rules. A **handler never writes SQL**, and a **repository never touches HTTP**. That keeps all the SQL in one place, so it's easy to check that it's safe.

## Database

There is one table, `users`:

| Column | Notes |
| --- | --- |
| `id` | auto-numbered |
| `name` | required |
| `email` | must be unique, stored in lowercase |
| `password_hash` | the bcrypt hash. It is never sent back by the API |
| `role` | either `user` or `admin`, and `user` by default |
| `created_at`, `updated_at` | timestamps |

The database itself enforces that emails are unique and that role can only be `user` or `admin`. So even a bug in the Go code can't break those rules.

The table is created by a `.sql` file in `internal/database/migrations/`. It runs when the app starts, and each file only ever runs once. To change the database later, add a new file such as `002_something.sql`.

## Endpoints

Base URL: `https://omahti-backend.onrender.com` (or `http://localhost:8080` if you run it yourself).

| Method | Path | Who can use it | What it does |
| --- | --- | --- | --- |
| GET | `/api/health` | anyone | Checks the API and database are working |
| POST | `/api/auth/register` | anyone | Create an account |
| POST | `/api/auth/login` | anyone | Get a token |
| GET | `/api/me` | logged in | Shows your own account |
| GET | `/api/admin/users` | admins | Lists all users |
| PATCH | `/api/admin/users/{id}/role` | admins | Changes a user's role |

"Logged in" means sending your token in a header:

```
Authorization: Bearer <token>
```

### Register

```bash
curl -X POST https://omahti-backend.onrender.com/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Budi Santoso",
    "email": "budi@example.com",
    "password": "supersecret123"
  }'
```

Rules: `name` is 2 to 100 characters, `email` must be a real-looking address, and `password` is 8 to 72 characters.

Response (`201 Created`):

```json
{
  "message": "registration successful",
  "user": {
    "id": 1,
    "name": "Budi Santoso",
    "email": "budi@example.com",
    "role": "user",
    "created_at": "2026-11-20T19:38:02+07:00",
    "updated_at": "2026-11-20T19:38:02+07:00"
  }
}
```

Everyone starts as a `user`. If you send `"role": "admin"` in the request, it is ignored.

### Login

```bash
curl -X POST https://omahti-backend.onrender.com/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{ "email": "budi@example.com", "password": "supersecret123" }'
```

Response (`200 OK`):

```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "expires_at": "2026-11-21T19:38:02+07:00",
  "user": { "id": 1, "name": "Budi Santoso", "email": "budi@example.com", "role": "user" }
}
```

The token lasts 24 hours. A wrong password and an unknown email both get the same message: `email or password is wrong`.

### Me

```bash
curl https://omahti-backend.onrender.com/api/me \
  -H "Authorization: Bearer <token>"
```

### List users (admin)

```bash
curl "https://omahti-backend.onrender.com/api/admin/users?page=1&per_page=20" \
  -H "Authorization: Bearer <admin token>"
```

```json
{ "users": [ ... ], "page": 1, "per_page": 20, "total": 42 }
```

`per_page` can't be more than 100.

### Change a role (admin)

```bash
curl -X PATCH https://omahti-backend.onrender.com/api/admin/users/2/role \
  -H "Authorization: Bearer <admin token>" \
  -H 'Content-Type: application/json' \
  -d '{ "role": "admin" }'
```

The role must be `user` or `admin`. An admin can't remove their own admin role, so the system can't end up with no admin.

### Making the first admin

Nobody can sign up as an admin, so you make the first one by hand in the database:

```sql
UPDATE users SET role = 'admin' WHERE email = 'you@example.com';
```

Then log in again. The role is stored inside the token, so an old token still says `user`.

### Errors

Every error looks the same:

```json
{ "error": "email or password is wrong" }
```

| Status | Meaning |
| --- | --- |
| 400 | Something in your request is missing or invalid |
| 401 | No token, a bad token, or wrong login details |
| 403 | You're logged in, but you're not allowed to do this |
| 404 | That endpoint or user doesn't exist |
| 409 | That email is already registered |
| 413 | The request is bigger than 1 MB |
| 500 | A problem on the server's side (the details go to the logs, not to you) |

## Security

- **SQL injection.** Every query uses placeholders (`$1`, `$2`), so user input is treated as plain data and never as SQL. Nothing is ever glued into a query. There's a test that registers a user named `Budi'); DROP TABLE users; --`. The name is saved as ordinary text and the table is fine.
- **Passwords.** Hashed with bcrypt, which adds a random salt and is deliberately slow. The hash is never included in any response.
- **Tokens.** Signed JWTs (HS256) with an expiry. The server only accepts its own signing method, so a fake token claiming `"alg": "none"` is rejected. Tests cover tampered, expired, unsigned and wrongly-signed tokens.
- **401 vs 403.** 401 means "I don't know who you are". 403 means "I know who you are, and you can't do this". A normal user calling an admin endpoint gets a 403.
- **No making yourself admin.** The server decides the role when you register and ignores any `role` you send. Only an existing admin can change it.
- **Same login message.** A wrong password and an unknown email get the same error message, so the response text doesn't reveal whether an email has an account.
- **Other protections.** Request bodies are limited to 1 MB. CORS only allows listed websites. Server errors are logged but only a generic message is sent back. The server has timeouts so slow connections can't hog it, and it shuts down gracefully.

## Tests

```bash
make test
```

There are 51 test cases:

- **`internal/auth`** tests password hashing and every way a token can be invalid.
- **`internal/handler`** sends real requests through the real router into a real PostgreSQL database. It covers registering, input checks, duplicate emails, login, `/api/me`, 401 vs 403, role changes, the SQL injection attempt, the JSON 404 and CORS.

The handler tests use a real database because the rules worth testing (unique email, the role check, injection) live in PostgreSQL. They need `TEST_DATABASE_URL` in your `.env`. Without it they're skipped.

## Postman

1. In Postman, choose **Import** and pick [`docs/omahti-backend.postman_collection.json`](docs/omahti-backend.postman_collection.json).
2. `base_url` is already set to the live API. Change it to `http://localhost:8080` to test your own copy.
3. Press **Run collection**. All 14 requests run in order and check themselves.

Register uses a new email on every run, so you can run it as many times as you like. Login saves the token automatically, so the later requests don't need any copying.

The collection also tries things that should fail: a duplicate email, bad input, a wrong password, an unknown email, a SQL injection attempt and a forged token.

## Deployment

The API is deployed on Render using `render.yaml`. Every push to `main` rebuilds and redeploys it, and the database table is created on startup, so there are no extra steps.

To run it somewhere else, set these environment variables:

| Variable | Notes |
| --- | --- |
| `DATABASE_URL` | required |
| `JWT_SECRET` | required, at least 32 characters |
| `PORT` | default 8080 |
| `TOKEN_TTL` | default 24h |
| `BCRYPT_COST` | default 10 |
| `CORS_ALLOWED_ORIGINS` | websites allowed to call the API |

With Docker:

```bash
docker build -t omahti-backend .
docker run -p 8080:8080 --env-file .env omahti-backend
```
