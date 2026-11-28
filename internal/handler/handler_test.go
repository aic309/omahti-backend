package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"omahti-backend/internal/auth"
	"omahti-backend/internal/database"
	"omahti-backend/internal/handler"
	"omahti-backend/internal/repository"
)

var testPool *pgxpool.Pool

const testSecret = "test-secret-at-least-32-characters-long"

func TestMain(m *testing.M) {
	_ = godotenv.Load("../../.env")

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "TEST_DATABASE_URL is not set: skipping handler tests")
		os.Exit(0)
	}

	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect to test database: %v\n", err)
		os.Exit(1)
	}
	if err := database.Migrate(ctx, pool); err != nil {
		fmt.Fprintf(os.Stderr, "migrate test database: %v\n", err)
		os.Exit(1)
	}

	testPool = pool
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func newServer(t *testing.T) http.Handler {
	t.Helper()

	if _, err := testPool.Exec(context.Background(), `TRUNCATE users`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}

	h := &handler.Handler{
		Users:      repository.NewUserRepo(testPool),
		Tokens:     auth.NewTokenManager(testSecret, time.Hour),
		Pool:       testPool,
		BcryptCost: bcrypt.MinCost,
	}
	return h.Routes([]string{"http://localhost:3000"})
}

func do(t *testing.T, srv http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()

	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&out); err != nil {
		t.Fatalf("response is not JSON: %v (body: %s)", err, rec.Body.String())
	}
	return out
}

func registerAndLogin(t *testing.T, srv http.Handler, name, email, password string) (token string, userID int64) {
	t.Helper()

	body := fmt.Sprintf(`{"name":%q,"email":%q,"password":%q}`, name, email, password)
	if rec := do(t, srv, "POST", "/api/auth/register", "", body); rec.Code != http.StatusCreated {
		t.Fatalf("register: status = %d, body = %s", rec.Code, rec.Body.String())
	}

	loginBody := fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
	rec := do(t, srv, "POST", "/api/auth/login", "", loginBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: status = %d, body = %s", rec.Code, rec.Body.String())
	}

	out := decodeBody(t, rec)
	token, _ = out["token"].(string)
	if token == "" {
		t.Fatal("login returned no token")
	}

	user, _ := out["user"].(map[string]any)
	id, _ := user["id"].(float64)
	return token, int64(id)
}

func TestHealth(t *testing.T) {
	srv := newServer(t)

	rec := do(t, srv, "GET", "/api/health", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := decodeBody(t, rec)["database"]; got != "ok" {
		t.Errorf("database = %v, want ok", got)
	}
}

func TestRegister(t *testing.T) {
	srv := newServer(t)

	rec := do(t, srv, "POST", "/api/auth/register", "",
		`{"name":"Budi Santoso","email":"  BUDI@Example.COM  ","password":"supersecret123"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body = %s", rec.Code, rec.Body.String())
	}

	user := decodeBody(t, rec)["user"].(map[string]any)

	if user["email"] != "budi@example.com" {
		t.Errorf("email = %v, want budi@example.com", user["email"])
	}
	if user["role"] != "user" {
		t.Errorf("role = %v, want user", user["role"])
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Errorf("the response mentions a password: %s", rec.Body.String())
	}
}

func TestRegisterCannotSetOwnRole(t *testing.T) {
	srv := newServer(t)

	rec := do(t, srv, "POST", "/api/auth/register", "",
		`{"name":"Sneaky","email":"sneaky@example.com","password":"supersecret123","role":"admin"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body = %s", rec.Code, rec.Body.String())
	}

	user := decodeBody(t, rec)["user"].(map[string]any)
	if user["role"] != "user" {
		t.Fatalf("role = %v -- a registering user made themselves an admin", user["role"])
	}
}

func TestRegisterValidation(t *testing.T) {
	srv := newServer(t)

	cases := map[string]string{
		"empty body":       ``,
		"broken json":      `{"name":`,
		"missing name":     `{"email":"a@example.com","password":"supersecret123"}`,
		"short name":       `{"name":"A","email":"a@example.com","password":"supersecret123"}`,
		"missing email":    `{"name":"Budi","password":"supersecret123"}`,
		"invalid email":    `{"name":"Budi","email":"not-an-email","password":"supersecret123"}`,
		"email with space": `{"name":"Budi","email":"a b@example.com","password":"supersecret123"}`,
		"short password":   `{"name":"Budi","email":"a@example.com","password":"short"}`,
		"long password":    `{"name":"Budi","email":"a@example.com","password":"` + strings.Repeat("a", 73) + `"}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := do(t, srv, "POST", "/api/auth/register", "", body)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400, body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRegisterDuplicateEmail(t *testing.T) {
	srv := newServer(t)
	const body = `{"name":"Budi","email":"budi@example.com","password":"supersecret123"}`

	if rec := do(t, srv, "POST", "/api/auth/register", "", body); rec.Code != http.StatusCreated {
		t.Fatalf("first register: status = %d", rec.Code)
	}

	rec := do(t, srv, "POST", "/api/auth/register", "", body)
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}

func TestRegisterDuplicateEmailDifferentCase(t *testing.T) {
	srv := newServer(t)

	if rec := do(t, srv, "POST", "/api/auth/register", "",
		`{"name":"Budi","email":"budi@example.com","password":"supersecret123"}`); rec.Code != http.StatusCreated {
		t.Fatalf("first register: status = %d", rec.Code)
	}

	rec := do(t, srv, "POST", "/api/auth/register", "",
		`{"name":"Budi Lain","email":"BUDI@EXAMPLE.COM","password":"supersecret123"}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}

func TestLogin(t *testing.T) {
	srv := newServer(t)
	registerAndLogin(t, srv, "Budi", "budi@example.com", "supersecret123")

	t.Run("wrong password", func(t *testing.T) {
		rec := do(t, srv, "POST", "/api/auth/login", "",
			`{"email":"budi@example.com","password":"wrongpassword"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if got := decodeBody(t, rec)["error"]; got != "email or password is wrong" {
			t.Errorf("error = %v", got)
		}
	})

	t.Run("unknown email looks the same", func(t *testing.T) {
		rec := do(t, srv, "POST", "/api/auth/login", "",
			`{"email":"nobody@example.com","password":"supersecret123"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if got := decodeBody(t, rec)["error"]; got != "email or password is wrong" {
			t.Errorf("error = %v -- it differs from the wrong-password reply", got)
		}
	})
}

func TestMe(t *testing.T) {
	srv := newServer(t)
	token, userID := registerAndLogin(t, srv, "Budi", "budi@example.com", "supersecret123")

	t.Run("with a token", func(t *testing.T) {
		rec := do(t, srv, "GET", "/api/me", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
		}
		user := decodeBody(t, rec)["user"].(map[string]any)
		if int64(user["id"].(float64)) != userID {
			t.Errorf("id = %v, want %d", user["id"], userID)
		}
	})

	t.Run("rejected without a valid token", func(t *testing.T) {
		cases := map[string]string{
			"no token":      "",
			"garbage token": "abc123",
			"alg none": "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." +
				"eyJpc3MiOiJvbWFodGktYmFja2VuZCIsInN1YiI6IjEiLCJyb2xlIjoiYWRtaW4iLCJleHAiOjk5OTk5OTk5OTl9.",
		}
		for name, tok := range cases {
			t.Run(name, func(t *testing.T) {
				if rec := do(t, srv, "GET", "/api/me", tok, ""); rec.Code != http.StatusUnauthorized {
					t.Errorf("status = %d, want 401", rec.Code)
				}
			})
		}
	})
}

func TestAdminEndpointsNeedTheAdminRole(t *testing.T) {
	srv := newServer(t)
	userToken, _ := registerAndLogin(t, srv, "Budi", "budi@example.com", "supersecret123")

	t.Run("plain user is forbidden", func(t *testing.T) {
		if rec := do(t, srv, "GET", "/api/admin/users", userToken, ""); rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("no token is unauthorised", func(t *testing.T) {
		if rec := do(t, srv, "GET", "/api/admin/users", "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	adminToken, adminID := registerAndLogin(t, srv, "Admin", "admin@example.com", "supersecret123")
	if _, err := testPool.Exec(context.Background(),
		`UPDATE users SET role = 'admin' WHERE id = $1`, adminID); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	rec := do(t, srv, "POST", "/api/auth/login", "",
		`{"email":"admin@example.com","password":"supersecret123"}`)
	adminToken = decodeBody(t, rec)["token"].(string)

	t.Run("admin can list users", func(t *testing.T) {
		rec := do(t, srv, "GET", "/api/admin/users", adminToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
		}
		if total := decodeBody(t, rec)["total"]; total != float64(2) {
			t.Errorf("total = %v, want 2", total)
		}
	})

	t.Run("admin can promote someone", func(t *testing.T) {
		_, targetID := registerAndLogin(t, srv, "Target", "target@example.com", "supersecret123")

		path := fmt.Sprintf("/api/admin/users/%d/role", targetID)
		rec := do(t, srv, "PATCH", path, adminToken, `{"role":"admin"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
		}

		user := decodeBody(t, rec)["user"].(map[string]any)
		if user["role"] != "admin" {
			t.Errorf("role = %v, want admin", user["role"])
		}

		var role string
		if err := testPool.QueryRow(context.Background(),
			`SELECT role FROM users WHERE id = $1`, targetID).Scan(&role); err != nil {
			t.Fatalf("read role back: %v", err)
		}
		if role != "admin" {
			t.Errorf("stored role = %q, want admin", role)
		}
	})

	t.Run("admin cannot demote themselves", func(t *testing.T) {
		path := fmt.Sprintf("/api/admin/users/%d/role", adminID)
		rec := do(t, srv, "PATCH", path, adminToken, `{"role":"user"}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("an unknown role is refused", func(t *testing.T) {
		rec := do(t, srv, "PATCH", "/api/admin/users/1/role", adminToken, `{"role":"superadmin"}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("a missing user is a 404", func(t *testing.T) {
		rec := do(t, srv, "PATCH", "/api/admin/users/999999/role", adminToken, `{"role":"admin"}`)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404, body = %s", rec.Code, rec.Body.String())
		}
	})
}

func TestSQLInjectionIsTreatedAsData(t *testing.T) {
	srv := newServer(t)

	t.Run("in the name field", func(t *testing.T) {
		const body = `{"name":"Budi'); DROP TABLE users; --","email":"inject@example.com","password":"supersecret123"}`

		rec := do(t, srv, "POST", "/api/auth/register", "", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}

		user := decodeBody(t, rec)["user"].(map[string]any)
		if user["name"] != `Budi'); DROP TABLE users; --` {
			t.Errorf("name = %v, want it stored verbatim", user["name"])
		}

		var count int
		if err := testPool.QueryRow(context.Background(),
			`SELECT count(*) FROM users`).Scan(&count); err != nil {
			t.Fatalf("the users table is gone: %v", err)
		}
	})

	t.Run("in the login email field", func(t *testing.T) {
		rec := do(t, srv, "POST", "/api/auth/login", "",
			`{"email":"' OR 1=1 --","password":"anything"}`)

		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 400 or 401, body = %s", rec.Code, rec.Body.String())
		}
	})
}

func TestUnknownEndpoint(t *testing.T) {
	srv := newServer(t)

	rec := do(t, srv, "GET", "/api/does-not-exist", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if decodeBody(t, rec)["error"] == nil {
		t.Error("a 404 should still be JSON with an error field")
	}
}

func TestCORSOnlyAllowsListedOrigins(t *testing.T) {
	srv := newServer(t)

	t.Run("allowed origin is echoed", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/health", nil)
		req.Header.Set("Origin", "http://localhost:3000")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
			t.Errorf("Access-Control-Allow-Origin = %q", got)
		}
	})

	t.Run("other origins get nothing", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/health", nil)
		req.Header.Set("Origin", "https://evil.example.com")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("Access-Control-Allow-Origin = %q, want it unset", got)
		}
	})
}
