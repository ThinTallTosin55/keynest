import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router-dom'
import { signIn, signUp } from '../api/auth'
import { ApiError } from '../api/client'
import { safeNext, useAuth, useAuthActions } from '../lib/useAuth'

/** Sign-in and sign-up share one form; `mode` switches the copy and the endpoint. */
export default function AuthPage({ mode }: { mode: 'signin' | 'signup' }) {
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))
  const navigate = useNavigate()
  const { user } = useAuth()
  const { signedIn } = useAuthActions()

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')

  const submit = useMutation({
    mutationFn: () => (mode === 'signup' ? signUp(email, password) : signIn(email, password)),
    onSuccess: (u) => {
      signedIn(u)
      navigate(next, { replace: true })
    },
  })

  if (user) return <Navigate to={next} replace />

  const isSignup = mode === 'signup'
  const otherHref = `${isSignup ? '/signin' : '/signup'}${next !== '/' ? `?next=${encodeURIComponent(next)}` : ''}`
  const error = submit.error instanceof ApiError ? submit.error : submit.error ? new ApiError(0, 'unknown', 'Something went wrong.') : null

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (!submit.isPending) submit.mutate()
  }

  return (
    <div className="auth">
      <form className="auth-card" onSubmit={onSubmit} noValidate={false}>
        <h1>{isSignup ? 'Create your account' : 'Sign in'}</h1>
        <p className="muted">
          {next.startsWith('/checkout') ? 'Sign in to finish your order. Your cart is saved.' : isSignup ? 'Buy keys and see them any time in your order history.' : 'Welcome back.'}
        </p>

        <label className="field">
          <span>Email</span>
          <input type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label className="field">
          <span>Password</span>
          <input
            type="password"
            required
            minLength={isSignup ? 8 : undefined}
            maxLength={128}
            autoComplete={isSignup ? 'new-password' : 'current-password'}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          {isSignup && <small className="muted">At least 8 characters.</small>}
        </label>

        {error && (
          <p className="form-error" role="alert">
            {error.message}
            {error.code === 'email_taken' && (
              <>
                {' '}
                <Link to={otherHref}>Sign in instead</Link>
              </>
            )}
          </p>
        )}

        <button className="btn btn-primary btn-block" type="submit" disabled={submit.isPending}>
          {submit.isPending ? (isSignup ? 'Creating account…' : 'Signing in…') : isSignup ? 'Create account' : 'Sign in'}
        </button>

        <p className="auth-switch muted">
          {isSignup ? 'Already have an account?' : 'New to KeyNest?'} <Link to={otherHref}>{isSignup ? 'Sign in' : 'Create an account'}</Link>
        </p>
      </form>
    </div>
  )
}
