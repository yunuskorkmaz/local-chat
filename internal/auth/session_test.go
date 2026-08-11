package auth

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestIssueParseSessionRoundtrip(t *testing.T) {
	secret := "test-secret"
	cookie, err := IssueSession(secret, 42, "alice", "admin", time.Hour)
	if err != nil {
		t.Fatalf("IssueSession: %v", err)
	}
	userID, username, role, err := ParseSession(secret, cookie)
	if err != nil {
		t.Fatalf("ParseSession: %v", err)
	}
	if userID != 42 || username != "alice" || role != "admin" {
		t.Fatalf("got %d %q %q, want 42 alice admin", userID, username, role)
	}
}

func TestParseSessionRejectsExpired(t *testing.T) {
	secret := "test-secret"
	cookie, err := IssueSession(secret, 1, "bob", "member", -time.Hour)
	if err != nil {
		t.Fatalf("IssueSession: %v", err)
	}
	_, _, _, err = ParseSession(secret, cookie)
	if err == nil {
		t.Fatal("expected error for expired session")
	}
}

func TestParseSessionRejectsTampered(t *testing.T) {
	secret := "test-secret"
	cookie, err := IssueSession(secret, 1, "bob", "member", time.Hour)
	if err != nil {
		t.Fatalf("IssueSession: %v", err)
	}
	parts := strings.Split(cookie, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	tampered := strings.Replace(string(payload), "bob", "eve", 1)
	bad := base64.RawURLEncoding.EncodeToString([]byte(tampered)) + "." + parts[1]
	_, _, _, err = ParseSession(secret, bad)
	if err == nil {
		t.Fatal("expected error for tampered session")
	}
}

func TestParseSessionRejectsMalformed(t *testing.T) {
	secret := "test-secret"
	cases := []string{"", "no-dot", "....", "abc.def"}
	for _, c := range cases {
		_, _, _, err := ParseSession(secret, c)
		if err == nil {
			t.Fatalf("expected error for %q", c)
		}
	}
}

func TestGuestAndContext(t *testing.T) {
	g := Guest()
	if g.UserID != 0 || g.Role != "guest" {
		t.Fatalf("Guest() = %+v", g)
	}
	if got := FromContext(context.Background()); got != g {
		t.Fatalf("FromContext missing = %+v, want Guest", got)
	}
	a := Context{UserID: 7, Username: "carol", Role: "member"}
	ctx := WithContext(context.Background(), a)
	if got := FromContext(ctx); got != a {
		t.Fatalf("FromContext = %+v, want %+v", got, a)
	}
}
