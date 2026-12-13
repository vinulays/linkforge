package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/vinulays/linkforge/internal/link"
)

type LinkService interface {
	Create(context.Context, link.CreateInput) (link.Link, error)
	Resolve(context.Context, string) (link.Link, error)
}

type Handler struct {
	service LinkService
	baseURL string
	logger  *slog.Logger
}

func NewHandler(
	service LinkService,
	baseURL string,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		service: service,
		baseURL: strings.TrimRight(baseURL, "/"),
		logger:  logger,
	}
}

type createLinkRequest struct {
	URL       string     `json:"url"`
	ExpiresAt *time.Time `json:"expiresAt"`
	Alias     *string    `json:"alias"`
}

type createLinkResponse struct {
	ShortCode   string     `json:"shortCode"`
	ShortURL    string     `json:"shortUrl"`
	OriginalURL string     `json:"originalUrl"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
}

// Handles POST /api/links.
func (handler *Handler) CreateLink(
	responseWriter http.ResponseWriter,
	httpRequest *http.Request,
) {
	if httpRequest.Header.Get("Content-Type") != "application/json" {
		writeError(responseWriter, http.StatusUnsupportedMediaType,
			"Content-Type must be application/json")

		return
	}

	httpRequest.Body = http.MaxBytesReader(responseWriter, httpRequest.Body, 16*1024)

	decoder := json.NewDecoder(httpRequest.Body)
	decoder.DisallowUnknownFields()

	var request createLinkRequest

	if err := decoder.Decode(&request); err != nil {
		handler.handleDecodeError(responseWriter, err)

		return
	}

	// Reject multiple JSON values in one request.
	var extra any

	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(responseWriter, http.StatusBadRequest,
			"request must contain a single JSON object")

		return
	}

	record, err := handler.service.Create(
		httpRequest.Context(),
		link.CreateInput{
			Destination: request.URL,
			ExpiresAt:   request.ExpiresAt,
			Alias:       request.Alias,
		},
	)

	if err != nil {
		switch {
		case errors.Is(err, link.ErrInvalidURL):
			writeError(responseWriter, http.StatusBadRequest,
				"invalid destination URL")
		case errors.Is(err, link.ErrBlockedURL):
			writeError(responseWriter, http.StatusBadRequest, link.ErrBlockedURL.Error())
		case errors.Is(err, link.ErrInvalidExpiration):
			writeError(responseWriter, http.StatusBadRequest,
				"expiration must be in the future")
		case errors.Is(err, link.ErrInvalidAlias):
			writeError(responseWriter, http.StatusBadRequest, link.ErrInvalidAlias.Error())
		case errors.Is(err, link.ErrReservedAlias):
			writeError(responseWriter, http.StatusBadRequest, link.ErrReservedAlias.Error())
		case errors.Is(err, link.ErrConflict):
			writeError(responseWriter, http.StatusConflict, link.ErrConflict.Error())
		default:
			handler.logger.Error("failed to create link", "error", err)
			writeError(responseWriter, http.StatusInternalServerError,
				"internal server error")
		}

		return
	}

	response := createLinkResponse{
		ShortCode:   record.ShortCode,
		ShortURL:    handler.baseURL + "/" + record.ShortCode,
		OriginalURL: record.OriginalURL,
		CreatedAt:   record.CreatedAt,
		ExpiresAt:   record.ExpiresAt,
	}

	responseWriter.Header().Set("Location", response.ShortURL)
	responseWriter.Header().Set("Cache-Control", "no-store")

	writeJSON(responseWriter, http.StatusCreated, response)
}

// Handles GET /{code}.
func (handler *Handler) Redirect(
	responseWriter http.ResponseWriter,
	httpRequest *http.Request,
) {
	code := httpRequest.PathValue("code")

	record, err := handler.service.Resolve(httpRequest.Context(), code)

	if err != nil {
		if errors.Is(err, link.ErrNotFound) {
			writeError(responseWriter, http.StatusNotFound, "link not found")

			return
		}

		handler.logger.Error("failed to resolve link", "error", err)

		writeError(responseWriter, http.StatusInternalServerError,
			"internal server error")

		return
	}

	// Prevent clients or CDNs from caching editable redirects.
	responseWriter.Header().Set("Cache-Control", "no-store")

	http.Redirect(responseWriter, httpRequest, record.OriginalURL, http.StatusFound)
}

func (handler *Handler) handleDecodeError(
	w http.ResponseWriter,
	err error,
) {

	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeError(w, http.StatusRequestEntityTooLarge,
			"request body too large")

		return
	}

	writeError(w, http.StatusBadRequest,
		"invalid JSON request body")
}
