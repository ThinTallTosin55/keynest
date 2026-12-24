const eur = new Intl.NumberFormat('en-IE', { style: 'currency', currency: 'EUR' })

/** 2399 -> "€23.99" */
export function formatPrice(cents: number) {
  return eur.format(cents / 100)
}

/** Whole-number discount, e.g. 5999 -> 2399 gives 60. */
export function discountPercent(price: number, original: number | null) {
  if (!original || original <= price) return 0
  return Math.round((1 - price / original) * 100)
}
