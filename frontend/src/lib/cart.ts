import { useSyncExternalStore } from 'react'

/**
 * The cart lives in the browser (DECISIONS.md #4) so guests can fill it before
 * signing in. It stores only offer ids and quantities: prices, titles and stock
 * always come fresh from POST /api/cart/validate, so a stale or edited
 * localStorage entry can never change what someone pays.
 */
export interface CartItem {
  offer_id: number
  quantity: number
}

const KEY = 'keynest.cart.v1'
export const MAX_PER_OFFER = 10 // the API's per-offer limit

function read(): CartItem[] {
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    if (!Array.isArray(raw)) return []
    // Keep only well-formed items and rebuild each one with just the two known
    // fields: extra keys (e.g. a hand-edited "price_cents") would make the API
    // reject the whole cart, since it refuses unknown fields.
    return raw
      .filter((i) => Number.isInteger(i?.offer_id) && i.offer_id > 0 && Number.isInteger(i?.quantity) && i.quantity > 0)
      .map((i) => ({ offer_id: i.offer_id, quantity: Math.min(i.quantity, MAX_PER_OFFER) }))
  } catch {
    return [] // private mode, corrupt JSON, ...: start with an empty cart
  }
}

let items: CartItem[] = read()
const listeners = new Set<() => void>()

function write(next: CartItem[]) {
  items = next
  try {
    localStorage.setItem(KEY, JSON.stringify(next))
  } catch {
    // storage full or blocked: the cart still works for this tab
  }
  listeners.forEach((l) => l())
}

// Keep tabs in sync: the 'storage' event fires in other tabs when one tab writes.
if (typeof window !== 'undefined') {
  window.addEventListener('storage', (e) => {
    if (e.key === KEY) {
      items = read()
      listeners.forEach((l) => l())
    }
  })
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => {
    listeners.delete(l)
  }
}

export const cart = {
  /** Adds qty, capped at `max` (stock) and the per-offer limit. Returns the new quantity. */
  add(offerId: number, qty = 1, max = MAX_PER_OFFER) {
    const cap = Math.min(max, MAX_PER_OFFER)
    const current = items.find((i) => i.offer_id === offerId)?.quantity ?? 0
    const next = Math.min(current + qty, cap)
    write(
      current
        ? items.map((i) => (i.offer_id === offerId ? { ...i, quantity: next } : i))
        : [...items, { offer_id: offerId, quantity: next }],
    )
    return next
  },
  setQuantity(offerId: number, qty: number) {
    if (qty < 1) return cart.remove(offerId)
    write(items.map((i) => (i.offer_id === offerId ? { ...i, quantity: Math.min(qty, MAX_PER_OFFER) } : i)))
  },
  remove(offerId: number) {
    write(items.filter((i) => i.offer_id !== offerId))
  },
  clear() {
    write([])
  },
}

/** The cart items; components re-render when the cart changes in any tab. */
export function useCart() {
  return useSyncExternalStore(subscribe, () => items)
}

export function useCartCount() {
  return useCart().reduce((n, i) => n + i.quantity, 0)
}
