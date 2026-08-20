import { useState } from 'react'
import Dashboard from './pages/Dashboard'
import Products from './pages/Products'
import Categories from './pages/Categories'
import Orders from './pages/Orders'
import Vouchers from './pages/Vouchers'
import './styles.css'

const TABS = {
  dashboard: ['Tổng quan', Dashboard],
  products: ['Sản phẩm', Products],
  categories: ['Danh mục', Categories],
  orders: ['Đơn hàng', Orders],
  vouchers: ['Mã giảm giá', Vouchers],
}

export default function App() {
  const [tab, setTab] = useState('dashboard')
  const Page = TABS[tab][1]

  return (
    <main>
      <h1>ecom-perf · Admin</h1>
      <nav>
        {Object.entries(TABS).map(([key, [label]]) => (
          <button key={key} className={key === tab ? 'active' : ''} onClick={() => setTab(key)}>
            {label}
          </button>
        ))}
      </nav>
      <Page />
    </main>
  )
}
