import { Link } from 'react-router-dom'

// Placeholder until this evening, when the banner, best sellers and deals
// blocks (each from its own API endpoint) replace it.
export default function HomePage() {
  return (
    <div className="state">
      <h1>Game keys from trusted sellers</h1>
      <p className="muted">Instant digital delivery. Compare offers and pay the lowest price.</p>
      <Link to="/store" className="btn btn-primary">
        Browse the store
      </Link>
    </div>
  )
}
