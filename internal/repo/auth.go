package repo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

var ErrNotFound = errors.New("not found")

type Auth struct{ s *Store }

func NewAuth(s *Store) *Auth { return &Auth{s: s} }

// UserByToken là đường Cơ bản của chủ đề #3: mỗi lần gọi tốn đúng 2 query Mongo
// (một cho sessions, một cho users). Bản Cải tiến ở Task 8 cache kết quả này.
func (a *Auth) UserByToken(ctx context.Context, token string) (*domain.User, error) {
	var sess domain.Session
	err := a.s.Sessions().FindOne(ctx, bson.M{"token": token}).Decode(&sess)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if time.Now().After(sess.ExpiresAt) {
		return nil, ErrNotFound
	}

	var u domain.User
	err = a.s.Users().FindOne(ctx, bson.M{"_id": sess.UserID}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// IssueToken tạo session mới cho email đã tồn tại. Dùng cho endpoint login.
func (a *Auth) IssueToken(ctx context.Context, email string) (string, error) {
	var u domain.User
	err := a.s.Users().FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)

	_, err = a.s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: token, UserID: u.ID,
		ExpiresAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		return "", err
	}
	return token, nil
}
