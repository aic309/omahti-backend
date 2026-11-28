package auth_test

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"omahti-backend/internal/auth"
)

const testCost = bcrypt.MinCost

const testSecret = "test-secret-at-least-32-characters-long"

func TestHashPassword(t *testing.T) {
	const plain = "supersecret123"

	hash, err := auth.HashPassword(plain, testCost)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if hash == plain {
		t.Fatal("the password was stored as plain text")
	}
	if !auth.CheckPassword(hash, plain) {
		t.Error("the correct password was rejected")
	}
	if auth.CheckPassword(hash, "supersecret124") {
		t.Error("a wrong password was accepted")
	}

	again, err := auth.HashPassword(plain, testCost)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if again == hash {
		t.Error("two hashes of the same password are identical, so it is not salted")
	}
}

func TestHashPasswordRejectsTooLong(t *testing.T) {
	long := strings.Repeat("a", auth.MaxPasswordBytes+1)

	if _, err := auth.HashPassword(long, testCost); err == nil {
		t.Fatal("a password longer than 72 bytes was accepted")
	}
}

func TestCheckPasswordWithBrokenHash(t *testing.T) {
	if auth.CheckPassword("not-a-real-bcrypt-hash", "supersecret123") {
		t.Error("a malformed hash was accepted")
	}
}

func TestIssueAndParseToken(t *testing.T) {
	tokens := auth.NewTokenManager(testSecret, time.Hour)

	token, expiresAt, err := tokens.Issue(42, "admin")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if !expiresAt.After(time.Now()) {
		t.Errorf("expires_at %v is not in the future", expiresAt)
	}

	userID, role, err := tokens.Parse(token)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if userID != 42 {
		t.Errorf("user id = %d, want 42", userID)
	}
	if role != "admin" {
		t.Errorf("role = %q, want admin", role)
	}
}

func TestParseRejectsBadTokens(t *testing.T) {
	tokens := auth.NewTokenManager(testSecret, time.Hour)

	valid, _, err := tokens.Issue(1, "user")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	parts := strings.Split(valid, ".")
	sig := []byte(parts[2])
	sig[len(sig)/2] ^= 'a' ^ 'b'
	tampered := parts[0] + "." + parts[1] + "." + string(sig)

	otherSecret := auth.NewTokenManager("a-totally-different-secret-value-abc", time.Hour)
	foreign, _, err := otherSecret.Issue(1, "admin")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	expiredManager := auth.NewTokenManager(testSecret, -time.Hour)
	expired, _, err := expiredManager.Issue(1, "user")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	unsigned := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." +
		"eyJpc3MiOiJvbWFodGktYmFja2VuZCIsInN1YiI6IjEiLCJyb2xlIjoiYWRtaW4iLCJleHAiOjk5OTk5OTk5OTl9."

	cases := map[string]string{
		"empty":            "",
		"not a token":      "abc123",
		"tampered":         tampered,
		"signed elsewhere": foreign,
		"expired":          expired,
		"alg none":         unsigned,
		"no signature":     parts[0] + "." + parts[1] + ".",
	}

	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := tokens.Parse(token); err == nil {
				t.Errorf("Parse accepted a %s token", name)
			}
		})
	}
}
