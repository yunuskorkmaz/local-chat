package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const SessionCookieName = "session"

func IssueSession(secret string, userID int64, username, role string, ttl time.Duration) (string, error) {
	if secret == "" {
		return "", fmt.Errorf("empty session secret")
	}
	expiry := time.Now().Add(ttl).Unix()
	payload := fmt.Sprintf("%d|%s|%s|%d", userID, username, role, expiry)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	sig := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." +
		base64.RawURLEncoding.EncodeToString(sig), nil
}

func ParseSession(secret, cookieValue string) (userID int64, username, role string, err error) {
	if secret == "" {
		return 0, "", "", fmt.Errorf("empty session secret")
	}
	parts := strings.Split(cookieValue, ".")
	if len(parts) != 2 {
		return 0, "", "", fmt.Errorf("malformed session cookie")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return 0, "", "", fmt.Errorf("malformed session payload: %w", err)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, "", "", fmt.Errorf("malformed session signature: %w", err)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payloadBytes)
	expected := mac.Sum(nil)
	if !hmac.Equal(sig, expected) {
		return 0, "", "", fmt.Errorf("invalid session signature")
	}
	fields := strings.Split(string(payloadBytes), "|")
	if len(fields) != 4 {
		return 0, "", "", fmt.Errorf("malformed session payload fields")
	}
	userID, err = strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0, "", "", fmt.Errorf("malformed session user id: %w", err)
	}
	username = fields[1]
	role = fields[2]
	expiry, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil {
		return 0, "", "", fmt.Errorf("malformed session expiry: %w", err)
	}
	if time.Now().Unix() > expiry {
		return 0, "", "", fmt.Errorf("session expired")
	}
	return userID, username, role, nil
}
