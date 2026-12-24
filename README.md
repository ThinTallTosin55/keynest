# KeyNest

> **Demo project for the Eneba internship. Not affiliated with Eneba.**
> No real payment details are ever collected.

A digital game key marketplace in Eneba's style: store with filters, typo-tolerant
search, product pages with offers from several sellers, checkout that delivers a
key and sign-in.

- **Live app:** _coming soon_
- **API:** https://keynest-api-gp7a.onrender.com/api/health (free tier: the first request after a quiet spell can take up to a minute)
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

### Reseed on purpose

The server seeds only when the database is empty, so restarts never touch
your data. To wipe everything (users and orders included) and start fresh:

```bash
cd backend
DATABASE_URL=... go run ./cmd/reseed        # dry run: says what it would do
DATABASE_URL=... go run ./cmd/reseed -yes   # really does it
```

### Tests

```bash
cd backend
TEST_DATABASE_URL=postgres://postgres@localhost:5432/postgres?sslmode=disable go test ./...
```

Each test creates its own throwaway database, so tests never touch your data.

The key guarantee, "the same key can never be sold twice", has its own tests:

```bash
go test -race -run 'Concurrent|Deadlock|Expired|Reclaimed' -v ./internal/checkout/
```

- 20 buyers race for 1 key (5 rounds): exactly 1 wins, 19 get "sold out".
- 20 buyers race for 5 keys: exactly 5 win, with 5 different keys.
- Overlapping carts in opposite order never deadlock.
- An abandoned reservation is reclaimed by the next buyer, and the first buyer
  can no longer pay for it.

Removing `FOR UPDATE SKIP LOCKED` makes these tests fail (decision 29).

### Try checkout

Use card `4242 4242 4242 4242` to pay or `4000 0000 0000 0002` to see a
decline, with any future expiry and any CVC. Card details never leave the
browser; only the simulated result is sent.

## Deploying

1. **Neon:** create a project and copy the **direct** connection string (the
   host without `-pooler`). Our API is one long-running server with a small
   connection pool, which is what direct connections are for. The pooled string
   also works (search sets its options per transaction, and migrations and
   seeding only use transaction-level locks), but direct has fewer moving
   parts. See decision 21 in [DECISIONS.md](DECISIONS.md).
2. **Render:** New, then Blueprint, pick this repo (it reads `render.yaml`) and
   paste the Neon string into `DATABASE_URL`. The first start migrates and
   seeds the database.
3. **Vercel:** import this repo with Root Directory `frontend`. `vercel.json`
   forwards `/api/*` to the Render URL, so the browser sees one origin.

## API

| Method | Path | Notes |
|---|---|---|
| GET | `/api/health` | |
| GET | `/api/products` | `q, platform, region, min_price, max_price, sort, page, page_size` |
| GET | `/api/products/{slug}` | details, offers (cheapest first), other editions |
| GET | `/api/filters` | platforms, regions, price range, sort options |
| GET | `/api/search/suggest?q=` | up to 6 matching games for the header search, one row per game |
| POST | `/api/auth/signup` | `{email, password}`, sets the session cookie |
| POST | `/api/auth/signin` | `{email, password}`, sets the session cookie |
| POST | `/api/auth/signout` | ends the session |
| GET | `/api/auth/me` | the signed-in user (401 if none) |
| POST | `/api/cart/validate` | `{items: [{offer_id, quantity}]}` -> current prices, stock and problems |
| POST | `/api/orders` | sign-in; `Idempotency-Key` header; reserves keys for 10 minutes |
| POST | `/api/orders/{id}/pay` | sign-in; `{outcome: "success" \| "decline"}`; marks keys sold |
| GET | `/api/orders` | sign-in; order history with keys |
| GET | `/api/orders/{id}` | sign-in; one order (404 if it is not yours) |

_More endpoints are added as features land._

## Out of scope

Reviews, wishlists, admin panel, real payments, emails, search aliases
(e.g. "gta" for Grand Theft Auto V). See [DECISIONS.md](DECISIONS.md) for why.
