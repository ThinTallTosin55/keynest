import { useEffect, useState } from 'react'

// Temporary hello-world page: proves Vercel -> Render -> Neon works end to end.
// Replaced by the real app shell tomorrow.
export default function App() {
  const [status, setStatus] = useState('checking...')

  useEffect(() => {
    fetch('/api/health')
      .then((r) => r.json())
      .then((d: { status?: string }) => setStatus(d.status ?? 'unexpected response'))
      .catch(() => setStatus('API unreachable (Render may be waking up, try again in a minute)'))
  }, [])

  return (
    <>
      <div className="demo-banner">Demo project for the Eneba internship. Not affiliated with Eneba.</div>
      <main className="hello">
        <h1>KeyNest</h1>
        <p>API status: {status}</p>
      </main>
    </>
  )
}
