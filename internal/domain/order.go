package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type CartItem struct {
	ProductID bson.ObjectID `bson:"productId" json:"productId"`
	Name      string        `bson:"name"      json:"name"`
	Price     int64         `bson:"price"     json:"price"`
	Qty       int           `bson:"qty"       json:"qty"`
}

type Cart struct {
	ID        bson.ObjectID `bson:"_id"       json:"id"`
	Items     []CartItem    `bson:"items"     json:"items"`
	CreatedAt time.Time     `bson:"createdAt" json:"createdAt"`
}

type Shipping struct {
	Name    string `bson:"name"    json:"name"`
	Phone   string `bson:"phone"   json:"phone"`
	Address string `bson:"address" json:"address"`
}

type Order struct {
	ID          bson.ObjectID `bson:"_id"         json:"id"`
	Items       []CartItem    `bson:"items"       json:"items"`
	Shipping    Shipping      `bson:"shipping"    json:"shipping"`
	Total       int64         `bson:"total"       json:"total"`
	VoucherCode string        `bson:"voucherCode" json:"voucherCode"`
	Status      string        `bson:"status"      json:"status"`
	CreatedAt   time.Time     `bson:"createdAt"   json:"createdAt"`
}
