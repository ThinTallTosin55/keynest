import { useEffect, useState } from 'react'
import { cart, MAX_PER_OFFER, useCart } from '../lib/cart'

/** Adds one key of an offer, capped by its stock. Shows "Added" briefly as feedback. */
export default function AddToCartButton({ offerId, stock, big = false }: { offerId: number; stock: number; big?: boolean }) {
  const inCart = useCart().find((i) => i.offer_id === offerId)?.quantity ?? 0
  const [added, setAdded] = useState(false)
  useEffect(() => {
    if (!added) return
    const t = setTimeout(() => setAdded(false), 1500)
    return () => clearTimeout(t)
  }, [added])

  const full = inCart >= Math.min(stock, MAX_PER_OFFER)
  return (
    <button
      className={'btn btn-primary' + (big ? ' btn-block' : ' btn-small')}
      disabled={stock === 0 || full}
      onClick={() => {
        cart.add(offerId, 1, stock)
        setAdded(true)
      }}
    >
      {stock === 0 ? 'Out of stock' : added ? 'Added ✓' : full ? 'Max in cart' : inCart ? `Add another (${inCart} in cart)` : 'Add to cart'}
    </button>
  )
}
