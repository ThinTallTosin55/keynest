import { Link } from 'react-router-dom'
import type { ProductCard as Card } from '../api/types'
import { discountPercent, formatPrice } from '../lib/format'
import Cover from './Cover'

export default function ProductCard({ product: p }: { product: Card }) {
  const off = p.price_cents ? discountPercent(p.price_cents, p.original_price_cents) : 0
  return (
    <Link to={`/product/${p.slug}`} className="card">
      <div className="card-media">
        <Cover title={p.title} hue={p.cover_hue} platformLabel={p.platform_label} />
        {off > 0 && <span className="badge-discount">-{off}%</span>}
      </div>
      <div className="card-body">
        <h3 className="card-title">{p.title}</h3>
        <div className="card-meta">
          <span className="chip">{p.activation}</span>
          <span className="chip chip-region">{p.region_label}</span>
        </div>
        <div className="card-price">
          {p.price_cents === null ? (
            <span className="sold-out">Sold out</span>
          ) : (
            <>
              <span className="price-from">From</span>
              <span className="price">{formatPrice(p.price_cents)}</span>
              {off > 0 && p.original_price_cents && (
                <s className="price-original">{formatPrice(p.original_price_cents)}</s>
              )}
            </>
          )}
        </div>
      </div>
    </Link>
  )
}
