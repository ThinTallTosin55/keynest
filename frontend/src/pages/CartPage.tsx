import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'
import { validateCart, type CartLine } from '../api/checkout'
import Cover from '../components/Cover'
import { EmptyState, ErrorState, Spinner } from '../components/States'
import { cart, MAX_PER_OFFER, useCart } from '../lib/cart'
import { formatPrice } from '../lib/format'

/** Cart: the browser holds offer ids and quantities; the API supplies everything else. */
export default function CartPage() {
  const items = useCart()
  const navigate = useNavigate()
  const { data, isPending, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['cart', items],
    queryFn: ({ signal }) => validateCart(items, signal),
    enabled: items.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 0, // always re-check stock and prices
  })

  if (items.length === 0) {
    return (
      <EmptyState title="Your cart is empty">
        <p className="muted">Find a game and add an offer from any seller.</p>
        <Link to="/store" className="btn btn-primary">
          Browse the store
        </Link>
      </EmptyState>
    )
  }
  if (isPending) return <Spinner label="Checking your cart" />
  if (isError) return <ErrorState error={error} onRetry={() => refetch()} />

  const count = data.lines.reduce((n, l) => n + (l.problem ? 0 : l.quantity), 0)

  return (
    <div className="cart">
      <h1>Cart</h1>
      <div className="cart-body">
        <ul className={'cart-lines' + (isFetching ? ' stale' : '')}>
          {data.lines.map((l) => (
            <CartRow key={l.offer_id} line={l} />
          ))}
        </ul>

        <aside className="summary" aria-label="Order summary">
          <h2>Summary</h2>
          <div className="summary-row">
            <span className="muted">
              {count} {count === 1 ? 'key' : 'keys'}
            </span>
            <span>{formatPrice(data.total_cents)}</span>
          </div>
          <div className="summary-row total">
            <span>Total</span>
            <span>{formatPrice(data.total_cents)}</span>
          </div>
          {!data.ok && <p className="form-error">Fix the items marked in red to continue.</p>}
          <button className="btn btn-primary btn-block" disabled={!data.ok || isFetching} onClick={() => navigate('/checkout')}>
            Go to checkout
          </button>
          <p className="muted small">Keys are delivered instantly after payment. Prices are checked again at checkout.</p>
        </aside>
      </div>
    </div>
  )
}

function CartRow({ line: l }: { line: CartLine }) {
  if (l.problem === 'not_found') {
    return (
      <li className="cart-line problem">
        <div className="cart-line-info">
          <span className="cart-line-title">This offer is no longer available</span>
        </div>
        <button className="btn btn-ghost" onClick={() => cart.remove(l.offer_id)}>
          Remove
        </button>
      </li>
    )
  }
  const max = Math.min(l.stock, MAX_PER_OFFER)
  return (
    <li className={'cart-line' + (l.problem ? ' problem' : '')}>
      <Link to={`/product/${l.slug}`} className="cart-line-cover">
        <Cover title={l.title} hue={l.cover_hue} />
      </Link>
      <div className="cart-line-info">
        <Link to={`/product/${l.slug}`} className="cart-line-title">
          {l.title}
        </Link>
        <span className="muted small">
          {l.platform_label} · {l.region_label} · {l.activation} · sold by {l.seller_name}
        </span>
        {l.problem === 'sold_out' && <span className="field-error">Sold out at this seller. Remove it to continue.</span>}
        {l.problem === 'not_enough_stock' && (
          <span className="field-error">
            Only {l.stock} left.{' '}
            <button className="link-button" onClick={() => cart.setQuantity(l.offer_id, l.stock)}>
              Set quantity to {l.stock}
            </button>
          </span>
        )}
      </div>
      <div className="stepper" aria-label={`Quantity of ${l.title}`}>
        <button aria-label="One less" onClick={() => cart.setQuantity(l.offer_id, l.quantity - 1)}>
          −
        </button>
        <span aria-live="polite">{l.quantity}</span>
        <button aria-label="One more" disabled={l.quantity >= max} onClick={() => cart.setQuantity(l.offer_id, l.quantity + 1)}>
          +
        </button>
      </div>
      <div className="cart-line-price">
        <span className="price">{formatPrice(l.line_total_cents)}</span>
        {l.quantity > 1 && <span className="muted small">{formatPrice(l.unit_price_cents)} each</span>}
        <button className="btn btn-ghost small" onClick={() => cart.remove(l.offer_id)}>
          Remove
        </button>
      </div>
    </li>
  )
}
