package link

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/vinulays/linkforge/internal/shortcode"
)

const maxCreateAttempts = 5

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (service *Service) Create(
	ctx context.Context,
	destination string,
	expiresAt *time.Time,
) (Link, error) {
	parsed, err := url.Parse(destination)

	if err != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Hostname() == "" ||
		parsed.User != nil ||
		strings.ContainsAny(destination, "\r\n\t") {
		return Link{}, ErrInvalidURL
	}

	now := time.Now().UTC()

	if expiresAt != nil && !expiresAt.After(now) {
		return Link{}, errors.New("expiration must be in the future")
	}

	for range maxCreateAttempts {
		if err := ctx.Err(); err != nil {
			return Link{}, err
		}

		code, err := shortcode.GenerateDefault()

		if err != nil {
			return Link{}, fmt.Errorf("generate short code: %w", err)
		}

		record := Link{
			ShortCode:   code,
			OriginalURL: destination,
			Status:      StatusActive,
			CreatedAt:   now,
			ExpiresAt:   expiresAt,
		}

		err = service.repo.Create(ctx, record)

		if err == nil {
			return record, nil
		}

		if errors.Is(err, ErrConflict) {
			continue
		}

		return Link{}, fmt.Errorf("save link: %w", err)
	}

	return Link{}, errors.New("unable to allocate unique short code")
}

func (service *Service) Resolve(
	ctx context.Context,
	code string,
) (Link, error) {
	record, err := service.repo.GetByCode(ctx, code)

	if err != nil {
		return Link{}, err
	}

	if !record.IsAvailable(time.Now().UTC()) {
		return Link{}, ErrNotFound
	}

	return record, nil
}
