import { useQuery, useQueryClient } from '@tanstack/react-query'
import { getMe, signOut, type User } from '../api/auth'

/** Current user from GET /api/auth/me, cached under ['me']. */
export function useAuth() {
  const { data, isPending } = useQuery({
    queryKey: ['me'],
    queryFn: ({ signal }) => getMe(signal),
    staleTime: 5 * 60_000,
  })
  return { user: data ?? null, isLoading: isPending }
}

/** Returns functions to update the cached user after sign-in or sign-out. */
export function useAuthActions() {
  const qc = useQueryClient()
  return {
    signedIn(user: User) {
      qc.setQueryData(['me'], user)
    },
    async signOut() {
      await signOut()
      qc.setQueryData(['me'], null)
      qc.removeQueries({ queryKey: ['orders'] }) // never show one user's orders to the next
    },
  }
}

/**
 * Only allow redirects to our own pages. "next" comes from the URL, so
 * without this check /signin?next=https://evil.example would send people
 * off-site after signing in (an open redirect).
 */
export function safeNext(next: string | null, fallback = '/') {
  return next && next.startsWith('/') && !next.startsWith('//') && !next.startsWith('/\\') ? next : fallback
}
