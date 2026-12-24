import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { getFilters, getProducts } from '../api/catalog'
import type { Facet } from '../api/types'
import Pager from '../components/Pager'
import ProductCard from '../components/ProductCard'
import { CardGridSkeleton, EmptyState, ErrorState } from '../components/States'

/**
 * Store: filters, sorting and paging.
 *
 * The URL query string is the single source of truth. Every control just
 * rewrites the URL; the product list query is keyed on it and the backend does
 * the filtering. That makes results shareable and the back button "just works".
 */
export default function StorePage() {
  const [params, setParams] = useSearchParams()
  const [showFilters, setShowFilters] = useState(false) // mobile only

  const filters = useQuery({ queryKey: ['filters'], queryFn: ({ signal }) => getFilters(signal), staleTime: 5 * 60_000 })
  const products = useQuery({
    queryKey: ['products', params.toString()],
    queryFn: ({ signal }) => getProducts(params, signal),
    placeholderData: keepPreviousData, // keep the old grid visible while the next page loads
  })

  const q = params.get('q') ?? ''

  /**
   * Set or clear one or more params. Any change other than the page resets to page 1.
   *
   * Starts from window.location.search, not the `params` from this render:
   * React Router updates the address bar at once but re-renders a moment later
   * (a transition), so two quick changes (tick a platform, then pick a sort)
   * would otherwise build the second URL from stale params and drop the first.
   */
  function update(changes: Record<string, string | null>) {
    const next = new URLSearchParams(window.location.search)
    for (const [k, v] of Object.entries(changes)) {
      if (v === null || v === '') next.delete(k)
      else next.set(k, v)
    }
    if (!('page' in changes)) next.delete('page')
    setParams(next)
  }

  function toggleListValue(key: string, value: string) {
    const current = (new URLSearchParams(window.location.search).get(key) ?? '').split(',').filter(Boolean)
    const next = current.includes(value) ? current.filter((v) => v !== value) : [...current, value]
    update({ [key]: next.join(',') || null })
  }

  function setPage(page: number) {
    update({ page: page > 1 ? String(page) : null })
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  const activeFilterCount = ['platform', 'region', 'min_price', 'max_price'].filter((k) => params.get(k)).length
  const data = products.data

  return (
    <div className="store">
      <div className="store-head">
        <div>
          <h1>{q ? `Results for "${q}"` : 'Store'}</h1>
          {data && (
            <p className="muted">
              {data.total} {data.total === 1 ? 'product' : 'products'}
            </p>
          )}
        </div>
        <div className="store-tools">
          <button className="btn btn-secondary filters-toggle" onClick={() => setShowFilters((s) => !s)} aria-expanded={showFilters}>
            Filters{activeFilterCount > 0 ? ` (${activeFilterCount})` : ''}
          </button>
          <label className="sort">
            <span className="muted">Sort by</span>
            <select
              value={data?.sort ?? params.get('sort') ?? ''}
              onChange={(e) => update({ sort: e.target.value })}
            >
              {(filters.data?.sort_options ?? [])
                .filter((o) => o.value !== 'relevance' || q)
                .map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
            </select>
          </label>
        </div>
      </div>

      <div className="store-body">
        <aside className={'sidebar' + (showFilters ? ' open' : '')} aria-label="Filters">
          {filters.isError ? (
            <ErrorState error={filters.error} onRetry={() => filters.refetch()} />
          ) : (
            <>
              <FacetGroup
                title="Platform"
                facets={filters.data?.platforms}
                selected={params.get('platform')}
                onToggle={(v) => toggleListValue('platform', v)}
              />
              <FacetGroup
                title="Region"
                facets={filters.data?.regions}
                selected={params.get('region')}
                onToggle={(v) => toggleListValue('region', v)}
              />
              <PriceFilter
                // A new key remounts the inputs when the URL's price changes
                // elsewhere (e.g. "Clear filters"), so they never show stale values.
                key={`${params.get('min_price')}-${params.get('max_price')}`}
                min={params.get('min_price')}
                max={params.get('max_price')}
                onApply={(min, max) => update({ min_price: min, max_price: max })}
              />
              {activeFilterCount > 0 && (
                <button
                  className="btn btn-ghost clear-filters"
                  onClick={() => update({ platform: null, region: null, min_price: null, max_price: null })}
                >
                  Clear filters
                </button>
              )}
            </>
          )}
        </aside>

        <section className="results" aria-live="polite" aria-busy={products.isFetching}>
          {products.isPending ? (
            <CardGridSkeleton count={12} />
          ) : products.isError ? (
            <ErrorState error={products.error} onRetry={() => products.refetch()}>
              <button className="btn btn-secondary" onClick={() => setParams(new URLSearchParams())}>
                Reset all filters
              </button>
            </ErrorState>
          ) : data && data.items.length === 0 ? (
            <EmptyState title={q ? `No games match "${q}"` : 'No games match these filters'}>
              <p className="muted">Try a different spelling, or remove some filters.</p>
              {(activeFilterCount > 0 || q) && (
                <button className="btn btn-secondary" onClick={() => setParams(new URLSearchParams())}>
                  Clear search and filters
                </button>
              )}
            </EmptyState>
          ) : (
            data && (
              <>
                <div className={'grid' + (products.isPlaceholderData ? ' stale' : '')}>
                  {data.items.map((p) => (
                    <ProductCard key={p.slug} product={p} />
                  ))}
                </div>
                <Pager page={data.page} totalPages={data.total_pages} onPage={setPage} />
              </>
            )
          )}
        </section>
      </div>
    </div>
  )
}

function FacetGroup(props: { title: string; facets?: Facet[]; selected: string | null; onToggle: (v: string) => void }) {
  const selected = (props.selected ?? '').split(',')
  return (
    <fieldset className="facet">
      <legend>{props.title}</legend>
      {!props.facets && <div className="skeleton-line" />}
      {props.facets?.map((f) => (
        <label key={f.value} className="check">
          <input type="checkbox" checked={selected.includes(f.value)} onChange={() => props.onToggle(f.value)} />
          <span>{f.label}</span>
          <span className="facet-count">{f.count}</span>
        </label>
      ))}
    </fieldset>
  )
}

/**
 * Price inputs are in euros for people, cents for the API. They apply on
 * submit (Enter or the button), not on every keystroke, so typing "25" does
 * not fire a request for "2" first.
 */
function PriceFilter(props: { min: string | null; max: string | null; onApply: (min: string | null, max: string | null) => void }) {
  const toEuros = (cents: string | null) => (cents ? String(Number(cents) / 100) : '')
  const [min, setMin] = useState(toEuros(props.min))
  const [max, setMax] = useState(toEuros(props.max))

  const toCents = (euros: string) => {
    const n = Number(euros.replace(',', '.'))
    return euros.trim() === '' || !Number.isFinite(n) || n < 0 ? null : String(Math.round(n * 100))
  }

  return (
    <form
      className="facet"
      onSubmit={(e) => {
        e.preventDefault()
        let lo = toCents(min)
        let hi = toCents(max)
        if (lo && hi && Number(lo) > Number(hi)) [lo, hi] = [hi, lo] // forgive swapped values
        props.onApply(lo, hi)
      }}
    >
      <fieldset>
        <legend>Price (€)</legend>
        <div className="price-inputs">
          <input inputMode="decimal" placeholder="Min" aria-label="Minimum price in euros" value={min} onChange={(e) => setMin(e.target.value)} />
          <span className="muted">to</span>
          <input inputMode="decimal" placeholder="Max" aria-label="Maximum price in euros" value={max} onChange={(e) => setMax(e.target.value)} />
        </div>
        <button className="btn btn-secondary btn-small" type="submit">
          Apply
        </button>
      </fieldset>
    </form>
  )
}
