import { useQuery, type UseQueryResult } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { getBanners, getBestSellers, getDeals, type Banner, type HomeCard } from '../api/home'
import ProductCard from '../components/ProductCard'
import { CardGridSkeleton, ErrorState } from '../components/States'

/**
 * Homepage: three blocks, each loaded from its own endpoint by its own query.
 * They load and fail independently, so a broken deals endpoint shows a retry
 * box in its own section and leaves the banner and best sellers working.
 * No content is hardcoded here: titles, links and products all come from the API.
 */
export default function HomePage() {
  const banners = useQuery({ queryKey: ['home', 'banners'], queryFn: ({ signal }) => getBanners(signal), staleTime: 5 * 60_000 })
  const best = useQuery({ queryKey: ['home', 'best-sellers'], queryFn: ({ signal }) => getBestSellers(signal) })
  const deals = useQuery({ queryKey: ['home', 'deals'], queryFn: ({ signal }) => getDeals(signal) })

  return (
    <div className="home">
      <HeroBanner query={banners} />
      <Block title="Best sellers" seeAll="/store?sort=best_selling" query={best} />
      <Block title="Deals" subtitle="Biggest discounts from our sellers right now" query={deals} />
    </div>
  )
}

function Block(props: { title: string; subtitle?: string; seeAll?: string; query: UseQueryResult<HomeCard[]> }) {
  const { data, isPending, isError, error, refetch } = props.query
  return (
    <section className="home-block" aria-labelledby={`block-${props.title}`}>
      <div className="block-head">
        <div>
          <h2 id={`block-${props.title}`}>{props.title}</h2>
          {props.subtitle && <p className="muted">{props.subtitle}</p>}
        </div>
        {props.seeAll && (
          <Link to={props.seeAll} className="see-all">
            See all
          </Link>
        )}
      </div>
      {isPending ? (
        <CardGridSkeleton count={4} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : data.length === 0 ? (
        <p className="muted">Nothing here right now. Check back soon.</p>
      ) : (
        <div className="grid row">
          {data.map((p) => (
            <ProductCard key={p.slug} product={p} />
          ))}
        </div>
      )}
    </section>
  )
}

const ROTATE_MS = 7000

function HeroBanner({ query }: { query: UseQueryResult<Banner[]> }) {
  const [index, setIndex] = useState(0)
  const [paused, setPaused] = useState(false)
  const banners = query.data ?? []
  const count = banners.length

  // Auto-advance, unless paused (hover or keyboard focus) or the user asked
  // their system for reduced motion.
  useEffect(() => {
    if (count < 2 || paused || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const t = setInterval(() => setIndex((i) => (i + 1) % count), ROTATE_MS)
    return () => clearInterval(t)
  }, [count, paused])

  if (query.isPending) return <div className="hero hero-skeleton skeleton-line" aria-label="Loading banner" />
  if (query.isError) return <ErrorState error={query.error} onRetry={() => query.refetch()} />
  if (count === 0) return null

  const b = banners[index % count]
  // Links come from the database; only follow paths on our own site.
  const href = b.link.startsWith('/') && !b.link.startsWith('//') ? b.link : '/store'
  const style = {
    background: `radial-gradient(circle at 85% 20%, hsl(${(b.hue + 40) % 360} 85% 60% / 0.55), transparent 50%),
                 linear-gradient(120deg, hsl(${b.hue} 60% 30%), hsl(${(b.hue + 30) % 360} 65% 14%))`,
  }

  return (
    <section
      className="hero"
      style={style}
      aria-roledescription="carousel"
      aria-label="Featured"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
    >
      <div className="hero-content" aria-live="polite">
        <h1>{b.title}</h1>
        <p>{b.subtitle}</p>
        <Link to={href} className="btn btn-primary">
          {b.cta_label}
        </Link>
      </div>
      {count > 1 && (
        <div className="hero-dots">
          {banners.map((x, i) => (
            <button
              key={x.id}
              className={'hero-dot' + (i === index % count ? ' active' : '')}
              aria-label={`Show banner ${i + 1} of ${count}: ${x.title}`}
              aria-current={i === index % count}
              onClick={() => setIndex(i)}
            />
          ))}
        </div>
      )}
    </section>
  )
}
