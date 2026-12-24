import { useSyncExternalStore } from 'react'
import { isAnyRequestSlow, subscribeSlow } from '../api/client'

/** Shown while any request takes longer than 4 s: Render's free tier is waking up. */
export default function SlowNotice() {
  const slow = useSyncExternalStore(subscribeSlow, isAnyRequestSlow)
  if (!slow) return null
  return (
    <div className="slow-notice" role="status">
      <span className="spinner small" /> Waking up the server. The free hosting tier sleeps when idle, so the first load can take up to a minute.
    </div>
  )
}
