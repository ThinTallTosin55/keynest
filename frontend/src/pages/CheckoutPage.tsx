import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ApiError } from '../api/client'
import { payOrder, reserveOrder, validateCart } from '../api/checkout'
import { EmptyState, ErrorState, Spinner } from '../components/States'
import { cart, useCart, type CartItem } from '../lib/cart'
import { formatCardNumber, formatExpiry, simulatedOutcome, validateCard, type CardForm } from '../lib/card'
import { formatPrice } from '../lib/format'

/**
 * Checkout:
 *  1. Re-validate the cart (fresh prices and stock).
 *  2. Reserve the keys: POST /api/orders with an Idempotency-Key. The key is
 *     kept in sessionStorage per cart, so a refresh or React's development
 *     double-run returns the SAME order instead of reserving twice.
 *  3. Show a countdown until the reservation expires.
 *  4. Check the card in the browser, then send only success/decline.
 */
export default function CheckoutPage() {
  const items = useCart()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [attempt, setAttempt] = useState(0) // bump to start a fresh reservation
  const { key: idem, existed: alreadyReserved } = idempotencyKeyFor(items, attempt)

  const validated = useQuery({
    queryKey: ['cart', items],
    queryFn: ({ signal }) => validateCart(items, signal),
    enabled: items.length > 0,
    staleTime: 0,
  })

  // Reserving is idempotent (same key, same order), so it is safe to run it
  // like a fetch: TanStack Query dedupes it and never re-runs it by itself.
  //
  // If this tab already reserved for this cart (e.g. after a refresh), we go
  // straight to the replay. We must NOT wait for the cart check: our own
  // reservation holds the keys, so the cart check would report them as sold
  // out and block checkout. The server returns the existing order instead.
  const reservation = useQuery({
    queryKey: ['reservation', idem],
    queryFn: async ({ signal }) => {
      const o = await reserveOrder(items, validated.data?.total_cents, idem, signal)
      markReserved(idem)
      return o
    },
    enabled: alreadyReserved || !!validated.data?.ok,
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
    refetchOnMount: false,
  })
  const order = reservation.data

  // A reused key can return an order that already failed or expired
  // (e.g. a refresh after a decline): start a new attempt. Adjusting state
  // during render (once per dead order) avoids an extra effect pass.
  const [retiredOrder, setRetiredOrder] = useState<number | null>(null)
  if (order && (order.status === 'failed' || order.status === 'expired') && retiredOrder !== order.id) {
    setRetiredOrder(order.id)
    setAttempt((a) => a + 1)
  }

  const remaining = useCountdown(order?.status === 'pending' ? order.expires_at : null)
  const reservationExpired = order?.status === 'pending' && remaining <= 0

  const pay = useMutation({
    mutationFn: (outcome: 'success' | 'decline') => payOrder(order!.id, outcome),
    onSuccess: (paid) => {
      cart.clear()
      forgetIdempotencyKeys()
      qc.invalidateQueries({ queryKey: ['orders'] })
      qc.invalidateQueries({ queryKey: ['products'] }) // stock changed
      navigate(`/orders/${paid.id}?new=1`, { replace: true })
    },
  })

  function startOver() {
    pay.reset()
    setAttempt((a) => a + 1)
    qc.invalidateQueries({ queryKey: ['cart'] })
  }

  if (items.length === 0) {
    return (
      <EmptyState title="Your cart is empty">
        <Link to="/store" className="btn btn-primary">
          Browse the store
        </Link>
      </EmptyState>
    )
  }
  // Before a reservation exists, the cart check decides whether we may reserve.
  if (!order && !alreadyReserved) {
    if (validated.isPending) return <Spinner label="Checking your cart" />
    if (validated.isError) return <ErrorState error={validated.error} onRetry={() => validated.refetch()} />
    if (!validated.data.ok) {
      return (
        <EmptyState title="Some items in your cart changed">
          <p className="muted">An item sold out or has less stock than you picked. Review your cart to continue.</p>
          <Link to="/cart" className="btn btn-primary">
            Review cart
          </Link>
        </EmptyState>
      )
    }
  }

  if (reservation.isError) {
    const err = reservation.error instanceof ApiError ? reservation.error : null
    return (
      <EmptyState title={err?.code === 'price_changed' ? 'Prices changed' : "We couldn't reserve your keys"}>
        <p className="muted">{err?.message ?? 'Something went wrong. Please try again.'}</p>
        <div className="state-actions">
          <Link to="/cart" className="btn btn-primary">
            Back to cart
          </Link>
          {(!err || err.status >= 500 || err.status === 0) && (
            <button className="btn btn-secondary" onClick={startOver}>
              Try again
            </button>
          )}
        </div>
      </EmptyState>
    )
  }

  const payErr = pay.error instanceof ApiError ? pay.error : null
  const declined = payErr?.code === 'payment_declined'
  const lost = payErr && ['reservation_expired', 'reservation_lost', 'order_failed'].includes(payErr.code)

  return (
    <div className="checkout">
      <h1>Checkout</h1>
      <div className="cart-body">
        <section className="pay-card">
          {!order ? (
            <div className="reserve-status">
              <span className="spinner small-teal" /> Reserving your keys…
            </div>
          ) : reservationExpired || lost ? (
            <div className="notice notice-warn" role="alert">
              <span>
                <strong>Your reservation ended.</strong> {payErr?.message ?? 'The keys were released so others can buy them.'}
              </span>
              <button className="btn btn-secondary btn-small" onClick={startOver}>
                Reserve again
              </button>
            </div>
          ) : declined ? null : (
            <div className="notice notice-ok" role="status">
              <span>
                <strong>Keys reserved for you</strong> for <span className="countdown">{formatRemaining(remaining)}</span>. Nobody else can buy them meanwhile.
              </span>
            </div>
          )}

          {declined && (
            <div className="notice notice-error" role="alert">
              <span>
                <strong>Card declined.</strong> {payErr.message}
              </span>
              <button className="btn btn-secondary btn-small" onClick={startOver}>
                Try another card
              </button>
            </div>
          )}

          <PaymentForm
            disabled={!order || order.status !== 'pending' || reservationExpired || !!lost || declined || pay.isPending}
            busy={pay.isPending}
            totalCents={order?.total_cents ?? validated.data?.total_cents ?? 0}
            onPay={(outcome) => pay.mutate(outcome)}
          />
          {payErr && !declined && !lost && <p className="form-error">{payErr.message}</p>}
        </section>

        <aside className="summary" aria-label="Order summary">
          <h2>Order summary</h2>
          {/* Once reserved, show exactly what the server reserved (its snapshot). */}
          {(order?.items ?? []).map((l) => (
            <div key={l.offer_id} className="summary-line">
              <span>
                {l.quantity} × {l.title}
                <span className="muted small">
                  {' '}
                  {l.platform_label} · {l.region_label} · {l.seller_name}
                </span>
              </span>
              <span>{formatPrice(l.unit_price_cents * l.quantity)}</span>
            </div>
          ))}
          {!order &&
            validated.data?.lines.map((l) => (
              <div key={l.offer_id} className="summary-line">
                <span>
                  {l.quantity} × {l.title}
                  <span className="muted small">
                    {' '}
                    {l.platform_label} · {l.region_label} · {l.seller_name}
                  </span>
                </span>
                <span>{formatPrice(l.line_total_cents)}</span>
              </div>
            ))}
          <div className="summary-row total">
            <span>Total</span>
            <span>{formatPrice(order?.total_cents ?? validated.data?.total_cents ?? 0)}</span>
          </div>
          <Link to="/cart" className="btn btn-ghost">
            Edit cart
          </Link>
        </aside>
      </div>
    </div>
  )
}

function PaymentForm(props: { disabled: boolean; busy: boolean; totalCents: number; onPay: (o: 'success' | 'decline') => void }) {
  const [card, setCard] = useState<CardForm>({ name: '', number: '', expiry: '', cvc: '' })
  const [touched, setTouched] = useState(false)
  const errors = validateCard(card)
  const show = (k: keyof CardForm) => (touched ? errors[k] : undefined)

  function submit(e: FormEvent) {
    e.preventDefault()
    setTouched(true)
    if (Object.keys(errors).length === 0 && !props.disabled) props.onPay(simulatedOutcome(card.number))
  }

  // autoComplete="off", no cc-* names and password-manager opt-outs: this is a
  // demo, so browsers should never offer to fill in a real saved card.
  const noFill = { autoComplete: 'off', 'data-1p-ignore': true, 'data-lpignore': 'true' } as const

  return (
    <form className="pay-form" onSubmit={submit} noValidate>
      <h2>Payment (simulated)</h2>
      <p className="demo-note">
        Demo only: no real card is charged and card details never leave your browser. Use <code>4242 4242 4242 4242</code> to pay, or{' '}
        <code>4000 0000 0000 0002</code> to see a decline. Any future expiry and any CVC work.
      </p>
      <label className="field">
        <span>Name on card</span>
        <input {...noFill} name="demo-holder" value={card.name} aria-invalid={!!show('name')} onChange={(e) => setCard({ ...card, name: e.target.value })} />
        {show('name') && <span className="field-error">{show('name')}</span>}
      </label>
      <label className="field">
        <span>Card number</span>
        <input
          {...noFill}
          name="demo-number"
          inputMode="numeric"
          placeholder="4242 4242 4242 4242"
          value={card.number}
          aria-invalid={!!show('number')}
          onChange={(e) => setCard({ ...card, number: formatCardNumber(e.target.value) })}
        />
        {show('number') && <span className="field-error">{show('number')}</span>}
      </label>
      <div className="field-row">
        <label className="field">
          <span>Expiry</span>
          <input
            {...noFill}
            name="demo-expiry"
            inputMode="numeric"
            placeholder="MM/YY"
            value={card.expiry}
            aria-invalid={!!show('expiry')}
            onChange={(e) => setCard({ ...card, expiry: formatExpiry(e.target.value) })}
          />
          {show('expiry') && <span className="field-error">{show('expiry')}</span>}
        </label>
        <label className="field">
          <span>CVC</span>
          <input
            {...noFill}
            name="demo-cvc"
            inputMode="numeric"
            placeholder="123"
            maxLength={4}
            value={card.cvc}
            aria-invalid={!!show('cvc')}
            onChange={(e) => setCard({ ...card, cvc: e.target.value.replace(/\D/g, '') })}
          />
          {show('cvc') && <span className="field-error">{show('cvc')}</span>}
        </label>
      </div>
      <button className="btn btn-primary btn-block" type="submit" disabled={props.disabled}>
        {props.busy ? 'Processing…' : `Pay ${formatPrice(props.totalCents)}`}
      </button>
    </form>
  )
}

// ---- helpers ----------------------------------------------------------------

const IDEM_PREFIX = 'keynest.idem.'

/**
 * One idempotency key per (cart contents, attempt), kept for this tab session.
 *
 * `existed` is true only once the server has confirmed a reservation for this
 * key (markReserved). Creating the key is not enough: React may render twice,
 * and the second render must not think we already reserved and skip the cart
 * and price checks.
 */
function idempotencyKeyFor(items: CartItem[], attempt: number): { key: string; existed: boolean } {
  const cartKey = items
    .map((i) => `${i.offer_id}x${i.quantity}`)
    .sort()
    .join(',')
  const storageKey = `${IDEM_PREFIX}${cartKey}#${attempt}`
  try {
    let key = sessionStorage.getItem(storageKey)
    if (!key) {
      key = crypto.randomUUID()
      sessionStorage.setItem(storageKey, key)
    }
    return { key, existed: sessionStorage.getItem(IDEM_PREFIX + 'reserved:' + key) === '1' }
  } catch {
    return { key: `${cartKey}#${attempt}#nostorage`, existed: false } // storage blocked: still stable for this page
  }
}

function markReserved(key: string) {
  try {
    sessionStorage.setItem(IDEM_PREFIX + 'reserved:' + key, '1')
  } catch {
    // ignore
  }
}

function forgetIdempotencyKeys() {
  try {
    Object.keys(sessionStorage)
      .filter((k) => k.startsWith(IDEM_PREFIX))
      .forEach((k) => sessionStorage.removeItem(k))
  } catch {
    // ignore
  }
}

/** Seconds left until `until` (ISO time), updated every second. */
function useCountdown(until: string | null) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!until) return
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [until])
  return until ? Math.max(0, Math.round((new Date(until).getTime() - now) / 1000)) : 0
}

function formatRemaining(seconds: number) {
  const m = Math.floor(seconds / 60)
  const s = seconds % 60
  return `${m}:${String(s).padStart(2, '0')}`
}
