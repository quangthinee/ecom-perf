package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type User struct {
	ID           bson.ObjectID `bson:"_id"          json:"id"`
	Email        string        `bson:"email"        json:"email"`
	Name         string        `bson:"name"         json:"name"`
	PasswordHash string        `bson:"passwordHash" json:"-"`
}

type Session struct {
	ID        bson.ObjectID `bson:"_id"       json:"id"`
	Token     string        `bson:"token"     json:"token"`
	UserID    bson.ObjectID `bson:"userId"    json:"userId"`
	ExpiresAt time.Time     `bson:"expiresAt" json:"expiresAt"`
}
