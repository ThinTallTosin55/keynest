import { api } from './client'
import type { ProductCard } from './types'

// One function per homepage block: each has its own endpoint (DECISIONS.md #8).

export interface Banner {
  id: number
  title: string
  subtitle: string
  cta_label: string
  link: string
  hue: number
}

export interface HomeCard extends ProductCard {
  units_sold?: number
  discount_percent?: number
}

export const getBanners = (signal?: AbortSignal) =>
  api<{ banners: Banner[] }>('/api/home/banners', { signal }).then((r) => r.banners)

export const getBestSellers = (signal?: AbortSignal) =>
  api<{ items: HomeCard[] }>('/api/home/best-sellers', { signal }).then((r) => r.items)

export const getDeals = (signal?: AbortSignal) => api<{ items: HomeCard[] }>('/api/home/deals', { signal }).then((r) => r.items)
