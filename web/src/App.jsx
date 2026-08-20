import { useState } from 'react'
import CartPanel from './components/CartPanel'
import { useCart } from './lib/cart'
import { go, useHashRoute } from './lib/route'
import Catalog from './views/Catalog'
import Checkout from './views/Checkout'
import OrderDone from './views/OrderDone'
import ProductDetail from './views/ProductDetail'
import './styles.css'

export default function App() {
  const cart = useCart()
  const route = useHashRoute()
  const [cartOpen, setCartOpen] = useState(false)
  // Đơn vừa đặt chỉ sống trong bộ nhớ: nó không phải thứ chia sẻ được bằng URL,
  // và cũng không nên hiện lại cho người mở #/done từ một tab mới.
  const [placed, setPlaced] = useState(null)

  // Thêm vào giỏ thì mở luôn panel: không có phản hồi nào khác cho thấy thao
  // tác đã ăn, và badge nhích một đơn vị ở góc màn hình thì dễ bỏ sót.
  function add(product) {
    cart.add(product)
    setCartOpen(true)
  }

  const showDone = route.name === 'done' && placed
  const showCatalog = route.name === 'catalog' || (route.name === 'done' && !placed)

  return (
    <div className="shell">
      <header className="topbar">
        <button type="button" className="wordmark" onClick={() => go('/')}>
          ecom<span>-perf</span>
        </button>
        <button type="button" className="cart-btn" onClick={() => setCartOpen(true)}>
          Giỏ hàng
          {cart.count > 0 && <span className="badge mono">{cart.count}</span>}
        </button>
      </header>

      <main>
        {route.name === 'product' && (
          <ProductDetail id={route.id} onBack={() => go('/')} onAdd={add} />
        )}
        {route.name === 'checkout' && (
          <Checkout
            cart={cart}
            onBack={() => go('/')}
            onPlaced={(order) => { setPlaced(order); go('/done') }}
          />
        )}
        {showDone && <OrderDone order={placed} onBack={() => { setPlaced(null); go('/') }} />}
        {/* Catalog luôn được mount để giữ bộ lọc và trang hiện tại khi người
            dùng xem một sản phẩm rồi quay lại. */}
        <div hidden={!showCatalog}>
          <Catalog onOpen={(id) => go(`/p/${id}`)} onAdd={add} />
        </div>
      </main>

      <CartPanel
        cart={cart}
        open={cartOpen}
        onClose={() => setCartOpen(false)}
        onCheckout={() => { setCartOpen(false); go('/checkout') }}
      />
    </div>
  )
}
