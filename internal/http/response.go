package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(
	writer http.ResponseWriter,
	status int,
	payload any,
) {
	data, err := json.Marshal(payload)

	if err != nil {
		slog.Error("failed to marshal HTTP response", "error", err)
		http.Error(writer, "internal server error", http.StatusInternalServerError)

		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)

	if _, err := writer.Write(append(data, '\n')); err != nil {
		slog.Error("failed to write HTTP response", "error", err)
	}
}

func writeError(
	w http.ResponseWriter,
	status int,
	message string,
) {
	writeJSON(w, status, errorResponse{
		Error: message,
	})
}
