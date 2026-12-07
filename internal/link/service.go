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
	repo         Repository
	generateCode func() (string, error)
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, generateCode: shortcode.GenerateDefault}
}

func (service *Service) Create(
	ctx context.Context,
	input CreateInput,
) (Link, error) {
	parsed, err := url.Parse(input.Destination)

	if err != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Hostname() == "" ||
		parsed.User != nil ||
		strings.ContainsAny(input.Destination, "\r\n\t") {
		return Link{}, ErrInvalidURL
	}

	now := time.Now().UTC()

	if input.ExpiresAt != nil && !input.ExpiresAt.After(now) {
		return Link{}, ErrInvalidExpiration
	}

	if input.Alias != nil {
		if err := validateAlias(*input.Alias); err != nil {
			return Link{}, err
		}
	}

	for range maxCreateAttempts {
		if err := ctx.Err(); err != nil {
			return Link{}, err
		}

		var code string

		if input.Alias != nil {
			code = *input.Alias
		} else {
			code, err = service.generateCode()

			if err != nil {
				return Link{}, fmt.Errorf("generate short code: %w", err)
			}

			if isReservedCode(code) {
				continue
			}
		}

		record := Link{
			ShortCode:   code,
			OriginalURL: input.Destination,
			Status:      StatusActive,
			CreatedAt:   now,
			ExpiresAt:   input.ExpiresAt,
		}

		err = service.repo.Create(ctx, record)

		if err == nil {
			return record, nil
		}

		if input.Alias == nil && errors.Is(err, ErrConflict) {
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
