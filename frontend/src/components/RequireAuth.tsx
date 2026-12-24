import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useAuth } from '../lib/useAuth'
import { Spinner } from './States'

/**
 * Wraps pages that need a signed-in user (checkout, orders). Unsigned visitors
 * go to /signin?next=<this page> and come back after signing in.
 * The API enforces the same rule; this is only for a smooth experience.
 */
export default function RequireAuth({ children }: { children: ReactNode }) {
  const { user, isLoading } = useAuth()
  const location = useLocation()
  if (isLoading) return <Spinner label="Checking your session" />
  if (!user) {
    const next = location.pathname + location.search
    return <Navigate to={`/signin?next=${encodeURIComponent(next)}`} replace />
  }
  return children
}
