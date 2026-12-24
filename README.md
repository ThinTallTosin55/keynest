# KeyNest

> **Demo project for the Eneba internship. Not affiliated with Eneba.**
> No real payment details are ever collected.

A digital game key marketplace in Eneba's style: store with filters, typo-tolerant
search, product pages with offers from several sellers, checkout that delivers a
key and sign-in.

- **Live app:** _coming soon_
- **API:** _coming soon_
- **Decisions and trade-offs:** [DECISIONS.md](DECISIONS.md)

## Stack

| Part | Tech | Hosted on |
|---|---|---|
| Frontend | React, TypeScript, Vite | Vercel |
| Backend | Go (standard library + lib/pq), REST | Render (free) |
| Database | Postgres with pg_trgm | Neon (free) |

## Run locally

Requirements: Go 1.24+, Node 20+, Postgres 14+ (with the pg_trgm extension available).

```bash
# 1. Database
createdb keynest

# 2. Backend (migrates and seeds itself on first start)
cd backend
cp .env.example .env   # edit if needed
export $(cat .env | xargs)
go run ./cmd/server    # http://localhost:8080/api/health

# 3. Frontend (proxies /api to :8080)
cd ../frontend
npm install
npm run dev            # http://localhost:5173
```

### Tests

```bash
cd backend
TEST_DATABASE_URL=postgres://postgres@localhost:5432/postgres?sslmode=disable go test ./...
```

Each test creates its own throwaway database, so tests never touch your data.

## API

| Method | Path | Notes |
|---|---|---|
| GET | `/api/health` | |
| GET | `/api/products` | `q, platform, region, min_price, max_price, sort, page, page_size` |
| GET | `/api/products/{slug}` | details, offers (cheapest first), other editions |
| GET | `/api/filters` | platforms, regions, price range, sort options |
| GET | `/api/search/suggest?q=` | up to 6 matches for the header search |

_More endpoints are added as features land._

## Out of scope

Reviews, wishlists, admin panel, real payments, emails, search aliases
(e.g. "gta" for Grand Theft Auto V). See [DECISIONS.md](DECISIONS.md) for why.
