package service

import (
	"context"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
)

// UserCache là điểm cắm của chủ đề #3. nil = chế độ Cơ bản (luôn hỏi Mongo).
type UserCache interface {
	Get(ctx context.Context, token string) (*domain.User, bool)
	Set(ctx context.Context, token string, u *domain.User)
}

type Auth struct {
	repo  *repo.Auth
	cache UserCache
}

func NewAuth(a *repo.Auth, c UserCache) *Auth { return &Auth{repo: a, cache: c} }

func (a *Auth) UserByToken(ctx context.Context, token string) (*domain.User, error) {
	if a.cache != nil {
		if u, ok := a.cache.Get(ctx, token); ok {
			return u, nil
		}
	}
	u, err := a.repo.UserByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if a.cache != nil {
		a.cache.Set(ctx, token, u)
	}
	return u, nil
}

func (a *Auth) Login(ctx context.Context, email string) (string, error) {
	return a.repo.IssueToken(ctx, email)
}
