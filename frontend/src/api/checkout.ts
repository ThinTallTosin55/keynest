import type { CartItem } from '../lib/cart'
import { api } from './client'

export type CartProblem = 'not_found' | 'sold_out' | 'not_enough_stock'

export interface CartLine {
  offer_id: number
  slug: string
  title: string
  cover_hue: number
  platform: string
  platform_label: string
  region: string
  region_label: string
  activation: string
  seller_name: string
  unit_price_cents: number
  original_price_cents: number | null
  stock: number
  quantity: number
  line_total_cents: number
  problem: CartProblem | null
}

export interface ValidatedCart {
  lines: CartLine[]
  total_cents: number
  ok: boolean
}

export const validateCart = (items: CartItem[], signal?: AbortSignal) =>
  api<ValidatedCart>('/api/cart/validate', { method: 'POST', body: JSON.stringify({ items }), signal })

export interface OrderItem {
  offer_id: number
  slug: string
  title: string
  platform: string
  platform_label: string
  region: string
  region_label: string
  seller_name: string
  quantity: number
  unit_price_cents: number
  keys: string[] // only filled once paid
}

export interface Order {
  id: number
  status: 'pending' | 'paid' | 'failed' | 'expired'
  total_cents: number
  created_at: string
  expires_at: string
  paid_at: string | null
  items: OrderItem[]
}

/** Reserve keys. Same idempotencyKey = same order, so retries and double clicks are safe. */
export const reserveOrder = (items: CartItem[], expectedTotalCents: number | undefined, idempotencyKey: string, signal?: AbortSignal) =>
  api<Order>('/api/orders', {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify({ items, expected_total_cents: expectedTotalCents }),
    signal,
  })

/** Only the simulated outcome is sent. Card details never leave the browser. */
export const payOrder = (orderId: number, outcome: 'success' | 'decline') =>
  api<Order>(`/api/orders/${orderId}/pay`, { method: 'POST', body: JSON.stringify({ outcome }) })

export const getOrders = (signal?: AbortSignal) => api<{ orders: Order[] }>('/api/orders', { signal }).then((r) => r.orders)

export const getOrder = (id: string, signal?: AbortSignal) => api<Order>(`/api/orders/${encodeURIComponent(id)}`, { signal })
