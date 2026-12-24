import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { getSuggestions } from '../api/catalog'
import { formatPrice } from '../lib/format'
import { useDebounced } from '../lib/useDebounced'

/**
 * Header search, on every page.
 *
 * - Suggestions load 200 ms after the user stops typing (debounce), so we send
 *   one request per pause, not one per keystroke.
 * - TanStack Query passes an AbortSignal; when the query text changes, the
 *   outdated request is cancelled, so a slow old response can never overwrite
 *   newer results.
 * - Keyboard: Up/Down to move, Enter to open (or search all), Esc to close.
 *   Follows the WAI-ARIA combobox pattern so screen readers announce it.
 */
export default function SearchBox() {
  const navigate = useNavigate()
  const location = useLocation()
  const listId = useId()
  const wrapRef = useRef<HTMLDivElement>(null)

  const [text, setText] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)

  // On the store page, keep the box in sync with ?q= (e.g. after back/forward).
  // Adjusting state during render when the URL changes is React's recommended
  // alternative to copying it in an effect, and avoids an extra render.
  const urlQ = location.pathname === '/store' ? (new URLSearchParams(location.search).get('q') ?? '') : null
  const [syncedQ, setSyncedQ] = useState(urlQ)
  if (urlQ !== syncedQ) {
    setSyncedQ(urlQ)
    if (urlQ !== null) setText(urlQ)
  }

  const query = useDebounced(text.trim(), 200)
  const { data, isFetching } = useQuery({
    queryKey: ['suggest', query],
    queryFn: ({ signal }) => getSuggestions(query, signal),
    enabled: query.length >= 2,
    staleTime: 60_000,
    placeholderData: keepPreviousData, // keep old suggestions while new ones load
  })
  const items = query.length >= 2 ? (data?.items ?? []) : []
  const showList = open && query.length >= 2

  // Close when clicking outside the search box.
  useEffect(() => {
    function onDown(e: MouseEvent) {
      if (!wrapRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [])

  function goToProduct(slug: string) {
    setOpen(false)
    setActive(-1)
    navigate(`/product/${slug}`)
  }

  function searchAll(e?: FormEvent) {
    e?.preventDefault()
    const q = text.trim()
    setOpen(false)
    setActive(-1)
    navigate(q ? `/store?q=${encodeURIComponent(q)}` : '/store')
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' && items.length) {
      e.preventDefault()
      setOpen(true)
      setActive((i) => (i + 1) % items.length)
    } else if (e.key === 'ArrowUp' && items.length) {
      e.preventDefault()
      setActive((i) => (i <= 0 ? items.length - 1 : i - 1))
    } else if (e.key === 'Enter' && showList && active >= 0 && items[active]) {
      e.preventDefault()
      goToProduct(items[active].slug)
    } else if (e.key === 'Escape') {
      setOpen(false)
      setActive(-1)
    }
  }

  return (
    <div className="search" ref={wrapRef}>
      <form role="search" onSubmit={searchAll}>
        <svg className="search-icon" viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="11" cy="11" r="7" fill="none" stroke="currentColor" strokeWidth="2" />
          <path d="m20 20-4-4" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
        </svg>
        <input
          type="search"
          placeholder="Search games, e.g. Elden Ring"
          aria-label="Search games"
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={showList}
          aria-controls={listId}
          aria-activedescendant={active >= 0 ? `${listId}-${active}` : undefined}
          autoComplete="off"
          value={text}
          onChange={(e) => {
            setText(e.target.value)
            setOpen(true)
            setActive(-1)
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={onKeyDown}
        />
      </form>

      {showList && (
        <ul className="suggestions" id={listId} role="listbox" aria-label="Suggestions">
          {items.map((p, i) => (
            <li
              key={p.slug}
              id={`${listId}-${i}`}
              role="option"
              aria-selected={i === active}
              className={'suggestion' + (i === active ? ' active' : '')}
              // mousedown (not click) fires before the input loses focus
              onMouseDown={(e) => {
                e.preventDefault()
                goToProduct(p.slug)
              }}
              onMouseEnter={() => setActive(i)}
            >
              <span className="suggestion-swatch" style={{ background: `hsl(${p.cover_hue} 60% 40%)` }} />
              <span className="suggestion-text">
                <span className="suggestion-title">{p.title}</span>
                <span className="suggestion-meta">
                  {p.edition_count > 1 ? `${p.edition_count} editions` : `${p.platform_label} · ${p.region_label}`}
                </span>
              </span>
              <span className="suggestion-price">
                {p.price_cents === null ? (
                  'Sold out'
                ) : (
                  <>
                    {p.edition_count > 1 && <span className="price-from">from </span>}
                    {formatPrice(p.price_cents)}
                  </>
                )}
              </span>
            </li>
          ))}
          {items.length === 0 && !isFetching && (
            <li className="suggestion-empty" role="option" aria-selected="false" aria-disabled="true">
              No games match "{query}"
            </li>
          )}
          <li
            role="option"
            aria-selected="false"
            className="suggestion-all"
            onMouseDown={(e) => {
              e.preventDefault()
              searchAll()
            }}
          >
            See all results for "{text.trim()}"
          </li>
        </ul>
      )}
    </div>
  )
}
