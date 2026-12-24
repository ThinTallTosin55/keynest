import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import { getOrder, getOrders, type Order } from '../api/checkout'
import { EmptyState, ErrorState, Spinner } from '../components/States'
import { formatPrice } from '../lib/format'

const statusLabel: Record<Order['status'], string> = {
  paid: 'Paid',
  pending: 'Awaiting payment',
  failed: 'Declined',
  expired: 'Expired',
}

const dateTime = (iso: string) =>
  new Date(iso).toLocaleString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })

/** Order history: every order with its keys (keys only appear once paid). */
export function OrdersPage() {
  const { data, isPending, isError, error, refetch } = useQuery({ queryKey: ['orders'], queryFn: ({ signal }) => getOrders(signal) })
  if (isPending) return <Spinner label="Loading your orders" />
  if (isError) return <ErrorState error={error} onRetry={() => refetch()} />
  if (data.length === 0) {
    return (
      <EmptyState title="No orders yet">
        <p className="muted">Keys you buy will appear here, so you can find them any time.</p>
        <Link to="/store" className="btn btn-primary">
          Browse the store
        </Link>
      </EmptyState>
    )
  }
  return (
    <div className="orders">
      <h1>Your orders</h1>
      <div className="order-list">
        {data.map((o) => (
          <OrderCard key={o.id} order={o} link />
        ))}
      </div>
    </div>
  )
}

/** One order. ?new=1 means we just came from a successful payment. */
export function OrderPage() {
  const { id = '' } = useParams()
  const [params] = useSearchParams()
  const { data, isPending, isError, error, refetch } = useQuery({ queryKey: ['orders', id], queryFn: ({ signal }) => getOrder(id, signal) })
  if (isPending) return <Spinner label="Loading your order" />
  if (isError) {
    if (error instanceof ApiError && error.status === 404) {
      return (
        <EmptyState title="Order not found">
          <Link to="/orders" className="btn btn-primary">
            Your orders
          </Link>
        </EmptyState>
      )
    }
    return <ErrorState error={error} onRetry={() => refetch()} />
  }
  return (
    <div className="orders">
      {params.get('new') && data.status === 'paid' && (
        <div className="notice notice-ok success-banner" role="status">
          <span>
            <strong>Payment successful.</strong> Your keys are below and are always available in your order history.
          </span>
        </div>
      )}
      <nav className="crumbs" aria-label="Breadcrumb">
        <Link to="/orders">Your orders</Link> <span aria-hidden="true">/</span> <span>Order #{data.id}</span>
      </nav>
      <OrderCard order={data} />
    </div>
  )
}

function OrderCard({ order: o, link = false }: { order: Order; link?: boolean }) {
  return (
    <article className="order-card">
      <header className="order-head">
        <div>
          <h2>{link ? <Link to={`/orders/${o.id}`}>Order #{o.id}</Link> : `Order #${o.id}`}</h2>
          <span className="muted small">{dateTime(o.paid_at ?? o.created_at)}</span>
        </div>
        <div className="order-head-right">
          <span className={`status status-${o.status}`}>{statusLabel[o.status]}</span>
          <span className="price">{formatPrice(o.total_cents)}</span>
        </div>
      </header>
      <ul className="order-items">
        {o.items.map((it) => (
          <li key={it.offer_id} className="order-item">
            <div className="order-item-info">
              <Link to={`/product/${it.slug}`} className="cart-line-title">
                {it.quantity} × {it.title}
              </Link>
              <span className="muted small">
                {it.platform_label} · {it.region_label} · sold by {it.seller_name} · {formatPrice(it.unit_price_cents)} each
              </span>
            </div>
            {it.keys.length > 0 && (
              <ul className="key-list" aria-label={`Keys for ${it.title}`}>
                {it.keys.map((k) => (
                  <li key={k}>
                    <KeyCode code={k} />
                  </li>
                ))}
              </ul>
            )}
          </li>
        ))}
      </ul>
      {o.status === 'failed' && <p className="muted small">The payment was declined and no keys were delivered.</p>}
      {o.status === 'expired' && <p className="muted small">The reservation expired before payment, so the keys were released.</p>}
    </article>
  )
}

function KeyCode({ code }: { code: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="key-code">
      <code>{code}</code>
      <button
        className="btn btn-secondary btn-small"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(code)
            setCopied(true)
            setTimeout(() => setCopied(false), 1500)
          } catch {
            // clipboard blocked: the code is still visible and selectable
          }
        }}
      >
        {copied ? 'Copied ✓' : 'Copy'}
      </button>
    </div>
  )
}
