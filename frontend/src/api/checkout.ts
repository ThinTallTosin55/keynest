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
