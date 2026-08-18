package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/redis/go-redis/v9"
)

const SessionTTL = 15 * time.Minute

type Session struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewSession(rdb *redis.Client, ttl time.Duration) *Session {
	return &Session{rdb: rdb, ttl: ttl}
}

func (s *Session) key(token string) string { return "sess:" + token }

func (s *Session) Get(ctx context.Context, token string) (*domain.User, bool) {
	b, err := s.rdb.Get(ctx, s.key(token)).Bytes()
	if err != nil {
		return nil, false
	}
	var u domain.User
	if err := json.Unmarshal(b, &u); err != nil {
		return nil, false
	}
	return &u, true
}

func (s *Session) Set(ctx context.Context, token string, u *domain.User) {
	b, err := json.Marshal(u)
	if err != nil {
		return
	}
	// Lỗi ghi cache không được làm hỏng request: cache là tối ưu, không phải nguồn sự thật.
	_ = s.rdb.Set(ctx, s.key(token), b, s.ttl).Err()
}
