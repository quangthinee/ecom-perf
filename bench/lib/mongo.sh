#!/usr/bin/env bash
# Các hàm thao tác trực tiếp với Mongo/Redis phục vụ đo đạc.
# Source file này, không chạy trực tiếp.

DB="${MONGO_DB:-ecom}"

mongo_eval() {
  docker compose exec -T mongo mongosh --quiet "$DB" --eval "$1"
}

index_on() {
  mongo_eval 'db.products.createIndex({categoryId: 1})' >/dev/null
  echo "index products.categoryId: BẬT"
}

index_off() {
  # Chỉ nuốt lỗi "index không tồn tại" (IndexNotFound) để hàm idempotent —
  # lỗi khác (write conflict, lỗi Mongo tạm thời...) phải được ném lại, nếu
  # không hàm sẽ báo TẮT trong khi index thật ra vẫn còn, làm sai lệch nhánh
  # "không index" của chủ đề #1 một cách âm thầm.
  mongo_eval 'try { db.products.dropIndex("categoryId_1") } catch (e) { if (e.codeName !== "IndexNotFound") throw e }' >/dev/null
  echo "index products.categoryId: TẮT"
}

index_state() {
  mongo_eval 'db.products.getIndexes().some(i => i.name === "categoryId_1") ? "on" : "off"'
}

# Truy vấn ở đây PHẢI khớp hệt với repo.Catalog.ListProducts (internal/repo/catalog.go):
# cùng filter, cùng .sort({_id: 1}), cùng skip(0)/limit(20) mà 01-index.js dùng
# (offset=0&limit=20). Nếu sau này ListProducts đổi query shape, sửa hàm này theo,
# nếu không bằng chứng explain() sẽ mô tả một truy vấn khác với truy vấn được đo.
explain_products() {
  [[ "$1" =~ ^[0-9a-fA-F]{24}$ ]] || { echo "explain_products: '$1' không phải ObjectId hợp lệ (24 hex)" >&2; return 1; }
  mongo_eval "JSON.stringify(db.products.find({categoryId: ObjectId('$1')}).sort({_id: 1}).skip(0).limit(20).explain('executionStats').executionStats)"
}

opcounters_query() {
  # opcounters.query là BSON Long — ép về Number để in ra số nguyên trần,
  # vì run.sh dùng $(( ... )) trên giá trị này (Long('...') làm bash lỗi cú pháp).
  mongo_eval 'Number(db.serverStatus().opcounters.query)'
}

count_claims() {
  mongo_eval 'db.user_vouchers.countDocuments({})'
}

# reset_vouchers đưa dữ liệu voucher về đúng trạng thái đầu: 500 suất, 500 slot
# trống, không có claim nào. Bắt buộc gọi trước mỗi lần chạy chủ đề #5.
reset_vouchers() {
  mongo_eval '
    db.user_vouchers.deleteMany({});
    db.vouchers.updateOne({code: "DEALHOT90"}, {$set: {availableCount: 500}});
    db.voucher_slots.updateMany({}, {$set: {userId: null, claimedAt: null}});
    "reset xong: " + db.voucher_slots.countDocuments({userId: null}) + " slot trống";
  '
}

redis_flush() {
  docker compose exec -T redis redis-cli FLUSHALL >/dev/null
  echo "redis: đã FLUSHALL"
}
