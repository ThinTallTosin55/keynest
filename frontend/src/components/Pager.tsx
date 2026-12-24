interface Props {
  page: number
  totalPages: number
  onPage: (page: number) => void
}

/** Page numbers with gaps: 1 … 4 5 6 … 12. The current page has aria-current. */
export default function Pager({ page, totalPages, onPage }: Props) {
  if (totalPages <= 1) return null

  const pages: (number | 'gap')[] = []
  for (let n = 1; n <= totalPages; n++) {
    if (n === 1 || n === totalPages || Math.abs(n - page) <= 1) pages.push(n)
    else if (pages[pages.length - 1] !== 'gap') pages.push('gap')
  }

  return (
    <nav className="pager" aria-label="Pages">
      <button className="pager-btn" disabled={page <= 1} onClick={() => onPage(page - 1)}>
        Previous
      </button>
      {pages.map((n, i) =>
        n === 'gap' ? (
          <span key={'gap' + i} className="pager-gap">
            …
          </span>
        ) : (
          <button
            key={n}
            className={'pager-btn' + (n === page ? ' active' : '')}
            aria-current={n === page ? 'page' : undefined}
            onClick={() => onPage(n)}
          >
            {n}
          </button>
        ),
      )}
      <button className="pager-btn" disabled={page >= totalPages} onClick={() => onPage(page + 1)}>
        Next
      </button>
    </nav>
  )
}
