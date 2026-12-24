import { ApiError, api } from './client'

export interface User {
  id: number
  email: string
}

/** The signed-in user, or null. A 401 is a normal answer here, not an error. */
export async function getMe(signal?: AbortSignal): Promise<User | null> {
  try {
    return (await api<{ user: User }>('/api/auth/me', { signal })).user
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return null
    throw err
  }
}

const post = <T>(path: string, body: unknown) =>
  api<T>(path, { method: 'POST', body: JSON.stringify(body) })

export const signUp = (email: string, password: string) =>
  post<{ user: User }>('/api/auth/signup', { email, password }).then((r) => r.user)

export const signIn = (email: string, password: string) =>
  post<{ user: User }>('/api/auth/signin', { email, password }).then((r) => r.user)

// Sent as JSON like every write: the API rejects non-JSON writes (CSRF defence).
export const signOut = () => post<null>('/api/auth/signout', {})
