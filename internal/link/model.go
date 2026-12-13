package link

import (
	"errors"
	"time"
)

const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

var (
	ErrNotFound          = errors.New("link not found")
	ErrConflict          = errors.New("short code already exists")
	ErrInvalidURL        = errors.New("invalid destination URL")
	ErrBlockedURL        = errors.New("destination URL is not allowed")
	ErrInvalidExpiration = errors.New("expiration must be in the future")
	ErrInvalidAlias      = errors.New("alias must be 3-32 ASCII letters, digits, hyphens, or underscores")
	ErrReservedAlias     = errors.New("alias is reserved")
)

type CreateInput struct {
	Destination string
	ExpiresAt   *time.Time
	Alias       *string
}

type Link struct {
	ShortCode   string
	OriginalURL string
	Status      string
	CreatedAt   time.Time
	ExpiresAt   *time.Time
}

func (link Link) IsAvailable(now time.Time) bool {
	if link.Status != StatusActive {
		return false
	}

	return link.ExpiresAt == nil || now.Before(*link.ExpiresAt)
}
