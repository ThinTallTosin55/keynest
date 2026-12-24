import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import { getProduct } from '../api/catalog'
import AddToCartButton from '../components/AddToCartButton'
import Cover from '../components/Cover'
import { EmptyState, ErrorState, Spinner } from '../components/States'
import { discountPercent, formatPrice } from '../lib/format'

/** Product page: details plus every seller's offer, cheapest in-stock first (sorted by the API). */
export default function ProductPage() {
  const { slug = '' } = useParams()
  const { data: p, isPending, isError, error, refetch } = useQuery({
    queryKey: ['product', slug],
    queryFn: ({ signal }) => getProduct(slug, signal),
  })

  if (isPending) return <Spinner label="Loading product" />
  if (isError) {
    if (error instanceof ApiError && error.status === 404) {
      return (
        <EmptyState title="We couldn't find that game">
          <Link to="/store" className="btn btn-primary">
            Browse the store
          </Link>
        </EmptyState>
      )
    }
    return <ErrorState error={error} onRetry={() => refetch()} />
  }

  const best = p.offers.find((o) => o.stock > 0)
  const off = best ? discountPercent(best.price_cents, best.original_price_cents) : 0

  return (
    <article className="product">
      <nav className="crumbs" aria-label="Breadcrumb">
        <Link to="/store">Store</Link> <span aria-hidden="true">/</span>{' '}
        <Link to={`/store?platform=${p.platform}`}>{p.platform_label}</Link> <span aria-hidden="true">/</span>{' '}
        <span>{p.title}</span>
      </nav>

      <div className="product-top">
        <div className="product-cover">
          <Cover title={p.title} hue={p.cover_hue} platformLabel={p.platform_label} size="large" />
        </div>

        <div className="product-info">
          <h1>
            {p.title} <span className="muted">{p.platform_label} Key</span>
          </h1>
          <div className="product-chips">
            <span className="chip">{p.activation}</span>
            <span className="chip chip-region">{p.region_label}</span>
            <span className="chip chip-muted">Digital key</span>
          </div>

          {p.editions.length > 1 && (
            <div className="editions">
              <h2 className="label">Other editions</h2>
              <div className="edition-list">
                {p.editions.map((e) => (
                  <Link
                    key={e.slug}
                    to={`/product/${e.slug}`}
                    className={'edition' + (e.slug === p.slug ? ' current' : '')}
                    aria-current={e.slug === p.slug ? 'page' : undefined}
                  >
                    <span>
                      {e.platform_label} · {e.region_label}
                    </span>
                    <span className="edition-price">{e.price_cents === null ? 'Sold out' : formatPrice(e.price_cents)}</span>
                  </Link>
                ))}
              </div>
            </div>
          )}

          <div className="buy-box">
            {best ? (
              <>
                <div className="buy-price">
                  <span className="price big">{formatPrice(best.price_cents)}</span>
                  {off > 0 && best.original_price_cents && (
                    <>
                      <s className="price-original">{formatPrice(best.original_price_cents)}</s>
                      <span className="badge-discount inline">-{off}%</span>
                    </>
                  )}
                </div>
                <p className="muted">
                  Best price from <strong>{best.seller_name}</strong> · {p.seller_count}{' '}
                  {p.seller_count === 1 ? 'seller' : 'sellers'} in stock
                </p>
                <div className="buy-actions">
                  <AddToCartButton offerId={best.id} stock={best.stock} big />
                </div>
              </>
            ) : (
              <p className="sold-out">Sold out at every seller</p>
            )}
          </div>
        </div>
      </div>

      <section className="offers" aria-labelledby="offers-h">
        <h2 id="offers-h">Offers ({p.offers.length})</h2>
        <ul className="offer-list">
          {p.offers.map((o) => {
            const d = discountPercent(o.price_cents, o.original_price_cents)
            return (
              <li key={o.id} className={'offer' + (o.stock === 0 ? ' out' : '')}>
                <div className="offer-seller">
                  <span className="seller-name">{o.seller_name}</span>
                  <span className="seller-rating" aria-label={`Rated ${o.seller_rating} out of 5`}>
                    ★ {o.seller_rating.toFixed(1)}
                  </span>
                </div>
                <div className="offer-stock">{o.stock === 0 ? 'Out of stock' : `${o.stock} in stock`}</div>
                <div className="offer-price">
                  {d > 0 && <span className="badge-discount inline">-{d}%</span>}
                  <span className="price">{formatPrice(o.price_cents)}</span>
                </div>
                <div className="offer-action">
                  <AddToCartButton offerId={o.id} stock={o.stock} />
                </div>
              </li>
            )
          })}
        </ul>
      </section>

      <section className="about">
        <h2>About the game</h2>
        <p>{p.description}</p>
        <dl className="facts">
          <div>
            <dt>Genre</dt>
            <dd>{p.genre}</dd>
          </div>
          <div>
            <dt>Publisher</dt>
            <dd>{p.publisher}</dd>
          </div>
          <div>
            <dt>Release date</dt>
            <dd>{new Date(p.release_date).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })}</dd>
          </div>
          <div>
            <dt>Activation</dt>
            <dd>{p.activation}</dd>
          </div>
        </dl>
      </section>
    </article>
  )
}
