package api

import "net/http"

// ConfigHandler tells the client what the server accepts, so an oversized
// upload can be refused before it is sent.
func ConfigHandler(maxFileSizeBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"guest_login":         true,
			"max_file_size_bytes": maxFileSizeBytes,
		})
	}
}
