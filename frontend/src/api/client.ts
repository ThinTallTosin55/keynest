// One fetch wrapper for every API call: JSON in and out, the session cookie
// sent automatically (same origin), errors turned into ApiError, and slow
// requests tracked so the UI can say "waking up the server".

export class ApiError extends Error {
  status: number
  code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

// ---- Slow request tracking (Render's free tier sleeps when idle) ----------

const SLOW_AFTER_MS = 4000
let slowCount = 0
const listeners = new Set<() => void>()

function setSlow(delta: number) {
  slowCount += delta
  listeners.forEach((l) => l())
}

/** For useSyncExternalStore: subscribe to changes in the slow request count. */
export function subscribeSlow(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function isAnyRequestSlow() {
  return slowCount > 0
}

// ---- Fetch -----------------------------------------------------------------

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  let markedSlow = false
  const timer = setTimeout(() => {
    markedSlow = true
    setSlow(1)
  }, SLOW_AFTER_MS)

  try {
    let res: Response
    try {
      res = await fetch(path, {
        ...init,
        headers: { Accept: 'application/json', ...(init.body ? { 'Content-Type': 'application/json' } : {}), ...init.headers },
      })
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') throw err // cancelled on purpose
      throw new ApiError(0, 'network', 'Could not reach the server. Check your connection and try again.')
    }

    const body = await res.json().catch(() => null)
    if (!res.ok) {
      const e = body?.error
      throw new ApiError(res.status, e?.code ?? 'http_' + res.status, e?.message ?? 'Something went wrong. Please try again.')
    }
    return body as T
  } finally {
    clearTimeout(timer)
    if (markedSlow) setSlow(-1)
  }
}
