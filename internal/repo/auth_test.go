package repo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestUserByTokenHetHanTraErrNotFound(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	uid := bson.NewObjectID()
	if _, err := s.Users().InsertOne(ctx, domain.User{ID: uid, Email: "e@e.com", Name: "E"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: "het-han", UserID: uid,
		ExpiresAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	_, err := repo.NewAuth(s).UserByToken(ctx, "het-han")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("err = %v, muốn ErrNotFound", err)
	}
}
