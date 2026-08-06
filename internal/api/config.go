package api

import "net/http"

func ConfigHandler(names []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"names": names})
	}
}
