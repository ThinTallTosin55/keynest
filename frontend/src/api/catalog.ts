import { api } from './client'
import type { Filters, ProductDetail, ProductList, Suggestions } from './types'

// The store's URL query string is passed straight through: the backend owns
// filtering, sorting and paging, and validates every parameter.
export const getProducts = (search: URLSearchParams, signal?: AbortSignal) =>
  api<ProductList>('/api/products?' + search.toString(), { signal })

export const getProduct = (slug: string, signal?: AbortSignal) =>
  api<ProductDetail>('/api/products/' + encodeURIComponent(slug), { signal })

export const getFilters = (signal?: AbortSignal) => api<Filters>('/api/filters', { signal })

export const getSuggestions = (q: string, signal?: AbortSignal) =>
  api<Suggestions>('/api/search/suggest?q=' + encodeURIComponent(q), { signal })
