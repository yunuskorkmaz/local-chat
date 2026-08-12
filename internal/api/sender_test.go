package api

import (
	"testing"

	"local-chat/internal/auth"
	"local-chat/internal/db"
)

func TestSanitizeGuestName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  Mavi Kedi 42  ", "Mavi Kedi 42"},
		{"Mavi\n\tKedi", "Mavi Kedi"},
		{"", ""},
		{"   ", ""},
		{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "aaaaaaaaaaaaaaaaaaaaaaaa"},
		{"Şahin Kırmızı", "Şahin Kırmızı"},
	}
	for _, tc := range cases {
		if got := sanitizeGuestName(tc.in); got != tc.want {
			t.Errorf("sanitizeGuestName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveSender(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if _, err := db.CreateUser(conn, "yunus", "sifre", "admin"); err != nil {
		t.Fatalf("create user: %v", err)
	}

	member := auth.Context{UserID: 1, Username: "yunus", Role: "admin"}
	if got := resolveSender(conn, member, "Mavi Kedi"); got != "yunus" {
		t.Errorf("logged-in sender = %q, want %q", got, "yunus")
	}

	guest := auth.Context{Role: "guest"}
	if got := resolveSender(conn, guest, "Mavi Kedi 42"); got != "Mavi Kedi 42" {
		t.Errorf("guest sender = %q, want %q", got, "Mavi Kedi 42")
	}
	if got := resolveSender(conn, guest, "  "); got != "Misafir" {
		t.Errorf("empty guest name = %q, want %q", got, "Misafir")
	}
	if got := resolveSender(conn, guest, "YuNuS"); got != "YuNuS (misafir)" {
		t.Errorf("impersonating guest name = %q, want %q", got, "YuNuS (misafir)")
	}
}
