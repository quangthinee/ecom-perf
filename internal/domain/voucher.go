package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Voucher struct {
	ID              bson.ObjectID `bson:"_id"             json:"id"`
	Code            string        `bson:"code"            json:"code"`
	DiscountPercent int           `bson:"discountPercent" json:"discountPercent"`
	AvailableCount  int           `bson:"availableCount"  json:"availableCount"`
}

type VoucherSlot struct {
	ID        bson.ObjectID  `bson:"_id"       json:"id"`
	VoucherID bson.ObjectID  `bson:"voucherId" json:"voucherId"`
	SlotIndex int            `bson:"slotIndex" json:"slotIndex"`
	UserID    *bson.ObjectID `bson:"userId"    json:"userId"`
	ClaimedAt *time.Time     `bson:"claimedAt" json:"claimedAt"`
}

type UserVoucher struct {
	ID        bson.ObjectID `bson:"_id"       json:"id"`
	UserID    bson.ObjectID `bson:"userId"    json:"userId"`
	VoucherID bson.ObjectID `bson:"voucherId" json:"voucherId"`
	ClaimedAt time.Time     `bson:"claimedAt" json:"claimedAt"`
}
