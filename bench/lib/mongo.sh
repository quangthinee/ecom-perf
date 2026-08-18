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
  # dropIndex ném lỗi nếu index không tồn tại — nuốt lỗi để hàm idempotent.
  mongo_eval 'try { db.products.dropIndex("categoryId_1") } catch (e) {}' >/dev/null
  echo "index products.categoryId: TẮT"
}

index_state() {
  mongo_eval 'db.products.getIndexes().some(i => i.name === "categoryId_1") ? "on" : "off"'
}

explain_products() {
  mongo_eval "JSON.stringify(db.products.find({categoryId: ObjectId('$1')}).limit(20).explain('executionStats').executionStats)"
}

opcounters_query() {
  mongo_eval 'db.serverStatus().opcounters.query'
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
