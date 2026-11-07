package link

import "context"

type Repository interface {
	Create(ctx context.Context, link Link) error
	GetByCode(ctx context.Context, code string) (Link, error)
}
