package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Category struct {
	ID   bson.ObjectID `bson:"_id"          json:"id"`
	Name string        `bson:"name"         json:"name"`
	Slug string        `bson:"slug"         json:"slug"`
}

type Product struct {
	ID         bson.ObjectID `bson:"_id"        json:"id"`
	Name       string        `bson:"name"       json:"name"`
	Price      int64         `bson:"price"      json:"price"`
	CategoryID bson.ObjectID `bson:"categoryId" json:"categoryId"`
	SKU        string        `bson:"sku"        json:"sku"`
	CreatedAt  time.Time     `bson:"createdAt"  json:"createdAt"`
}
