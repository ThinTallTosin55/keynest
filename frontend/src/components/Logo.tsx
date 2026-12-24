/** KeyNest logo: a key inside a rounded square, plus the wordmark. Our own design. */
export default function Logo() {
  return (
    <span className="logo">
      <svg viewBox="0 0 32 32" width="30" height="30" aria-hidden="true">
        <rect width="32" height="32" rx="8" fill="var(--primary)" />
        <circle cx="12" cy="16" r="5" fill="none" stroke="var(--primary-ink)" strokeWidth="3" />
        <path d="M17 16h10M23 16v4M26 16v3" stroke="var(--primary-ink)" strokeWidth="3" strokeLinecap="round" />
      </svg>
      <span className="logo-text">
        Key<span>Nest</span>
      </span>
    </span>
  )
}
