package httpapi

import (
	"log/slog"
	"net/http"
)

func NewRouter(
	service LinkService,
	baseURL string,
	logger *slog.Logger,
) http.Handler {
	mux := http.NewServeMux()

	handler := NewHandler(service, baseURL, logger)

	mux.HandleFunc("GET /health", func(responseWriter http.ResponseWriter, _ *http.Request) {
		responseWriter.Header().Set("Content-Type", "application/json")
		responseWriter.WriteHeader(http.StatusOK)

		if _, err := responseWriter.Write([]byte(`{"status":"ok"}`)); err != nil {
			logger.Error("failed to write health response", "error", err)
		}
	})

	mux.HandleFunc("POST /api/links", handler.CreateLink)

	mux.HandleFunc("GET /{code}", handler.Redirect)

	return mux
}
