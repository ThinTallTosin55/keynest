import { Link } from 'react-router-dom'
import { EmptyState } from '../components/States'

export default function NotFoundPage() {
  return (
    <EmptyState title="Page not found">
      <p className="muted">The link may be broken or the page may have moved.</p>
      <Link to="/" className="btn btn-primary">
        Go home
      </Link>
    </EmptyState>
  )
}
