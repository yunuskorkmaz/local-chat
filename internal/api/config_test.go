package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConfigHandler_ReturnsGuestLogin(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	rec := httptest.NewRecorder()
	ConfigHandler(25<<20)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["guest_login"] != true {
		t.Errorf("unexpected config body: %v", body)
	}
	if body["max_file_size_bytes"] != float64(25<<20) {
		t.Errorf("max_file_size_bytes = %v, want %d", body["max_file_size_bytes"], 25<<20)
	}
}
