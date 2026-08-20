import { formatVnd } from '../lib/format'

export default function CartPanel({ cart, open, onClose, onCheckout }) {
  if (!open) return null

  return (
    <>
      <div className="scrim" onClick={onClose} role="presentation" />
      <aside className="panel" aria-label="Giỏ hàng">
        <header className="panel-head">
          <h2>Giỏ hàng</h2>
          <button type="button" className="icon" onClick={onClose} aria-label="Đóng giỏ hàng">×</button>
        </header>

        {cart.items.length === 0 ? (
          <p className="empty">Giỏ đang trống. Chọn một sản phẩm để bắt đầu.</p>
        ) : (
          <>
            <ul className="cart-list">
              {cart.items.map((it) => (
                <li key={it.id}>
                  <div>
                    <p className="cart-name">{it.name}</p>
                    <p className="mono muted">{it.sku} · {formatVnd(it.price)}</p>
                  </div>
                  <div className="qty">
                    <button type="button" onClick={() => cart.setQty(it.id, it.qty - 1)} aria-label={`Bớt một ${it.name}`}>−</button>
                    <span className="mono">{it.qty}</span>
                    <button type="button" onClick={() => cart.setQty(it.id, it.qty + 1)} aria-label={`Thêm một ${it.name}`}>+</button>
                  </div>
                  <button type="button" className="icon" onClick={() => cart.remove(it.id)} aria-label={`Bỏ ${it.name} khỏi giỏ`}>×</button>
                </li>
              ))}
            </ul>

            <footer className="panel-foot">
              <p className="total">
                <span>Tạm tính</span>
                <span className="mono">{formatVnd(cart.total)}</span>
              </p>
              <button type="button" className="btn primary wide" onClick={onCheckout}>
                Đặt hàng
              </button>
            </footer>
          </>
        )}
      </aside>
    </>
  )
}
