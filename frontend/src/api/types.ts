// Shapes returned by the Go API. Money is always integer cents (EUR).

export interface ProductCard {
  slug: string
  title: string
  cover_hue: number
  platform: string
  platform_label: string
  region: string
  region_label: string
  activation: string
  price_cents: number | null // null = sold out
  original_price_cents: number | null // set when the cheapest offer is discounted
  seller_count: number
}

export interface ProductList {
  items: ProductCard[]
  total: number
  page: number
  page_size: number
  total_pages: number
  sort: string
}

export interface Offer {
  id: number
  seller_name: string
  seller_rating: number
  price_cents: number
  original_price_cents: number | null
  stock: number
}

export interface Edition {
  slug: string
  platform: string
  platform_label: string
  region: string
  region_label: string
  price_cents: number | null
}

export interface ProductDetail extends ProductCard {
  description: string
  genre: string
  publisher: string
  release_date: string
  offers: Offer[]
  editions: Edition[]
}

export interface Facet {
  value: string
  label: string
  count: number
}

export interface Filters {
  platforms: Facet[]
  regions: Facet[]
  min_price_cents: number
  max_price_cents: number
  sort_options: { value: string; label: string }[]
}

/** One header-search row per game, pointing at its cheapest in-stock edition. */
export interface Suggestion extends ProductCard {
  edition_count: number
}

export interface Suggestions {
  query: string
  items: Suggestion[]
}
