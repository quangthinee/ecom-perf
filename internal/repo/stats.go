package repo

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// File này gom mọi aggregation phục vụ trang Tổng quan của admin. Method vẫn
// gắn vào đúng repo sở hữu collection (Catalog / Order / Voucher) để không phát
// sinh thêm một repo mới phải wiring qua service, nhưng để chung một file thì
// dễ đọc cả nhóm cùng lúc và dùng chung được helper aggregate bên dưới.
//
// Toàn bộ thống kê ở đây đọc thẳng Mongo, không đi qua Redis query cache — cùng
// lý do đã ghi ở service.Admin: trang quản trị không được hiển thị số liệu cũ.

// aggregate chạy pipeline rồi decode toàn bộ kết quả vào []T. Luôn trả về slice
// khác nil để handler JSON serialize thành `[]` chứ không phải `null`.
func aggregate[T any](ctx context.Context, col *mongo.Collection, pipeline mongo.Pipeline) ([]T, error) {
	cur, err := col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	out := []T{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CategoryCount là số sản phẩm của một danh mục.
type CategoryCount struct {
	Name     string `bson:"name"     json:"name"`
	Products int64  `bson:"products" json:"products"`
}

func (c *Catalog) CountCategories(ctx context.Context) (int64, error) {
	return c.s.Categories().CountDocuments(ctx, bson.M{})
}

// ProductsPerCategory trả về `limit` danh mục nhiều sản phẩm nhất, giảm dần.
//
// Gom trên products rồi mới $lookup sang categories (chứ không duyệt từ phía
// categories) để $lookup chỉ phải chạy trên đúng `limit` document sau $limit,
// thay vì trên cả 200 danh mục.
func (c *Catalog) ProductsPerCategory(ctx context.Context, limit int) ([]CategoryCount, error) {
	return aggregate[CategoryCount](ctx, c.s.Products(), mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": "$categoryId", "products": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.D{{Key: "products", Value: -1}, {Key: "_id", Value: 1}}}},
		{{Key: "$limit", Value: int64(limit)}},
		{{Key: "$lookup", Value: bson.M{
			"from": "categories", "localField": "_id", "foreignField": "_id", "as": "cat",
		}}},
		// preserveNullAndEmptyArrays: danh mục bị xoá mà sản phẩm còn sót lại
		// vẫn phải hiện ra — im lặng bỏ qua thì tổng trên biểu đồ sẽ không khớp
		// với con số "15000 sản phẩm" ở hàng thống kê phía trên.
		{{Key: "$unwind", Value: bson.M{"path": "$cat", "preserveNullAndEmptyArrays": true}}},
		{{Key: "$project", Value: bson.M{
			"_id": 0, "products": 1, "name": bson.M{"$ifNull": bson.A{"$cat.name", "(không rõ)"}},
		}}},
	})
}

// OrderTotals là tổng số đơn và tổng doanh thu của toàn bộ collection orders.
type OrderTotals struct {
	Orders  int64 `bson:"orders"  json:"orders"`
	Revenue int64 `bson:"revenue" json:"revenue"`
}

func (o *Order) Totals(ctx context.Context) (OrderTotals, error) {
	rows, err := aggregate[OrderTotals](ctx, o.s.Orders(), mongo.Pipeline{
		{{Key: "$group", Value: bson.M{
			"_id": nil, "orders": bson.M{"$sum": 1}, "revenue": bson.M{"$sum": "$total"},
		}}},
	})
	if err != nil {
		return OrderTotals{}, err
	}
	// $group với _id: nil không sinh document nào khi collection rỗng. Với repo
	// này đó là trạng thái MẶC ĐỊNH chứ không phải ngoại lệ: seed không tạo đơn
	// và không script bench nào đặt hàng, nên orders rỗng cho tới khi có người
	// tự gọi API đặt hàng. Không phải lỗi.
	if len(rows) == 0 {
		return OrderTotals{}, nil
	}
	return rows[0], nil
}

// DailyOrders là số đơn và doanh thu của một ngày (UTC, dạng YYYY-MM-DD).
type DailyOrders struct {
	Date    string `bson:"date"    json:"date"`
	Orders  int64  `bson:"orders"  json:"orders"`
	Revenue int64  `bson:"revenue" json:"revenue"`
}

// DailySince gom đơn theo ngày UTC, tăng dần, chỉ gồm những ngày CÓ đơn.
// Việc chèn ngày trống để chuỗi liên tục là của tầng service — Mongo không biết
// khoảng thời gian mà biểu đồ muốn vẽ.
func (o *Order) DailySince(ctx context.Context, since time.Time) ([]DailyOrders, error) {
	return aggregate[DailyOrders](ctx, o.s.Orders(), mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"createdAt": bson.M{"$gte": since}}}},
		{{Key: "$group", Value: bson.M{
			"_id":     bson.M{"$dateToString": bson.M{"format": "%Y-%m-%d", "date": "$createdAt"}},
			"orders":  bson.M{"$sum": 1},
			"revenue": bson.M{"$sum": "$total"},
		}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id", Value: 1}}}},
		{{Key: "$project", Value: bson.M{"_id": 0, "date": "$_id", "orders": 1, "revenue": 1}}},
	})
}

// StatusCount là số đơn theo từng trạng thái.
type StatusCount struct {
	Status string `bson:"status" json:"status"`
	Count  int64  `bson:"count"  json:"count"`
}

func (o *Order) CountByStatus(ctx context.Context) ([]StatusCount, error) {
	return aggregate[StatusCount](ctx, o.s.Orders(), mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": "$status", "count": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.D{{Key: "count", Value: -1}, {Key: "_id", Value: 1}}}},
		{{Key: "$project", Value: bson.M{"_id": 0, "status": "$_id", "count": 1}}},
	})
}

// VoucherClaims là số lượt đã nhận, số suất còn lại và hạn mức gốc của voucher.
type VoucherClaims struct {
	Code      string `bson:"code"      json:"code"`
	Claimed   int64  `bson:"claimed"   json:"claimed"`
	Available int64  `bson:"available" json:"available"`
	Quantity  int64  `bson:"quantity"  json:"quantity"`
}

// TopClaimed trả về `limit` voucher được nhận nhiều nhất.
//
// Đếm trên user_vouchers — collection này được ghi ở CẢ hai chế độ của chủ đề
// #5 (basic lẫn slot), nên biểu đồ không đổi ý nghĩa khi lật feature flag.
// Voucher chưa ai nhận không xuất hiện: không có gì để vẽ.
//
// Available lấy nguyên availableCount trong document voucher chứ không suy ra
// bằng quantity - claimed. Ở chế độ Cơ bản hai con số này lệch nhau chính là
// biểu hiện của race condition mà bài đo — hiển thị số thô mới thấy được.
//
// Quantity đếm slot trong voucher_slots. Đây mới là hạn mức GỐC: Create luôn
// tạo đúng `quantity` slot ở cả hai chế độ, và số slot không bao giờ đổi sau
// đó. Không thể lấy claimed + available làm hạn mức — ở chế độ Cơ bản, đúng
// lúc race xảy ra thì availableCount không giảm kịp, nên tổng đó phình lên
// thành một con số không có thật (DB thật đang có voucher 500 lượt nhận mà
// availableCount vẫn là 500).
func (v *Voucher) TopClaimed(ctx context.Context, limit int) ([]VoucherClaims, error) {
	return aggregate[VoucherClaims](ctx, v.s.UserVouchers(), mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": "$voucherId", "claimed": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.D{{Key: "claimed", Value: -1}, {Key: "_id", Value: 1}}}},
		{{Key: "$limit", Value: int64(limit)}},
		{{Key: "$lookup", Value: bson.M{
			"from": "vouchers", "localField": "_id", "foreignField": "_id", "as": "v",
		}}},
		{{Key: "$unwind", Value: "$v"}},
		// $count trong sub-pipeline: đếm slot ngay trong Mongo thay vì kéo cả
		// 500 document slot của mỗi voucher về rồi mới $size.
		{{Key: "$lookup", Value: bson.M{
			"from": "voucher_slots",
			"let":  bson.M{"vid": "$_id"},
			"pipeline": bson.A{
				bson.M{"$match": bson.M{"$expr": bson.M{"$eq": bson.A{"$voucherId", "$$vid"}}}},
				bson.M{"$count": "n"},
			},
			"as": "slots",
		}}},
		{{Key: "$project", Value: bson.M{
			"_id": 0, "claimed": 1, "code": "$v.code", "available": "$v.availableCount",
			"quantity": bson.M{"$ifNull": bson.A{bson.M{"$first": "$slots.n"}, 0}},
		}}},
	})
}

// VoucherRow là một dòng trong bảng quản trị mã giảm giá.
type VoucherRow struct {
	ID              bson.ObjectID `bson:"_id"             json:"id"`
	Code            string        `bson:"code"            json:"code"`
	DiscountPercent int           `bson:"discountPercent" json:"discountPercent"`
	Claimed         int64         `bson:"claimed"         json:"claimed"`
	Quantity        int64         `bson:"quantity"        json:"quantity"`
	Available       int64         `bson:"available"       json:"available"`
}

// ListWithClaims liệt kê MỌI voucher kèm số lượt đã nhận và hạn mức gốc.
//
// Gom từ phía `vouchers` chứ không phải từ `user_vouchers` như TopClaimed:
// bảng quản trị phải hiện cả mã vừa tạo xong chưa ai đụng tới, nếu không admin
// tạo mã rồi nhìn vào bảng thấy trống và tưởng tạo hỏng.
//
// Quantity đếm slot (hạn mức gốc, không đổi) còn Available đọc thẳng
// availableCount (số thô). Để hai cột cạnh nhau là cố ý: ở chế độ Cơ bản của
// chủ đề #5, chúng lệch nhau, và đó chính là race condition hiện ra thành số.
func (v *Voucher) ListWithClaims(ctx context.Context) ([]VoucherRow, error) {
	countBy := func(from string) bson.M {
		return bson.M{
			"from": from,
			"let":  bson.M{"vid": "$_id"},
			"pipeline": bson.A{
				bson.M{"$match": bson.M{"$expr": bson.M{"$eq": bson.A{"$voucherId", "$$vid"}}}},
				bson.M{"$count": "n"},
			},
		}
	}
	slots := countBy("voucher_slots")
	slots["as"] = "slots"
	claims := countBy("user_vouchers")
	claims["as"] = "claims"

	return aggregate[VoucherRow](ctx, v.s.Vouchers(), mongo.Pipeline{
		{{Key: "$lookup", Value: slots}},
		{{Key: "$lookup", Value: claims}},
		{{Key: "$project", Value: bson.M{
			"code": 1, "discountPercent": 1,
			"available": "$availableCount",
			"quantity":  bson.M{"$ifNull": bson.A{bson.M{"$first": "$slots.n"}, 0}},
			"claimed":   bson.M{"$ifNull": bson.A{bson.M{"$first": "$claims.n"}, 0}},
		}}},
		{{Key: "$sort", Value: bson.D{{Key: "code", Value: 1}}}},
	})
}
