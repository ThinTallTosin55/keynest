# KeyNest

> **Demo project for the Eneba internship. Not affiliated with Eneba.**
> Keys are fake and no real payment details are ever collected.

A digital game key marketplace in Eneba's style. Following the brief, it does a
few features in depth rather than many on the surface.

- **Live site:** https://keynest-theta.vercel.app
- **Live API:** https://keynest-api-gp7a.onrender.com/api/health
- **Every decision and trade-off:** [DECISIONS.md](DECISIONS.md)

> The API runs on Render's free tier, which sleeps when idle. The first request
> after a quiet spell can take up to a minute; the site shows a "waking up the
> server" bar meanwhile.

**Try it:** search for `witchr` (typo on purpose), add an offer to the cart,
create an account at checkout, then pay with `4000 0000 0000 0002` to see a
decline and `4242 4242 4242 4242` to get a key. Any future expiry and any CVC.

![Homepage](docs/screenshots/home.jpg)

## What it does

| Feature | What is in it |
|---|---|
| **Search** | From every page. Copes with typos and partial names (`witchr`, `eldn ring`, `hogwrts`, `elden`) using Postgres `pg_trgm`. Suggestions as you type, one row per game, with arrow keys, Enter and Esc. |
| **Store** | Platform, region and price filters, five sort orders and page numbers, all done in SQL. The URL holds the state, so links can be shared and Back works. |
| **Product page** | Details, every seller's offer (in-stock and cheapest first) and the game's other platform and region editions. |
| **Cart** | Kept in the browser so guests can shop. Prices and stock are always re-checked by the API, with clear messages when something sells out. Synced across tabs. |
| **Checkout** | Reserves the keys for 10 minutes with a visible countdown, takes a simulated payment and delivers the key. **A key can never be sold twice**: proven by a test where 20 buyers race for 1 key (below). |
| **Auth** | Sign-up and sign-in with PBKDF2-hashed passwords and httpOnly session cookies. Checkout and order history require sign-in. |
| **Order history** | Every order with its status. Paid orders show their keys with a copy button. |
| **Homepage** | Banner, best sellers and deals, each loaded from its own endpoint. Nothing on the page is hardcoded, and one block failing does not break the others. |

Out of scope: reviews, wishlists, admin panel, real payments, emails and search
aliases (e.g. "gta" for Grand Theft Auto V).

| Search with typos | Product page and offers |
|---|---|
| ![Search suggestions](docs/screenshots/search.jpg) | ![Product page](docs/screenshots/product.jpg) |
| **Checkout with a reservation** | **Order with the delivered key** |
| ![Checkout](docs/screenshots/checkout.jpg) | ![Order](docs/screenshots/order.jpg) |

## How it fits together

```
Browser ──> Vercel (React app)
              │  /api/* is rewritten to Render, so the browser sees one origin
              │  and the session cookie can be httpOnly + SameSite=Lax
              v
            Render (Go REST API, one service, one package per feature)
              v
            Neon (Postgres + pg_trgm)
```

| Part | Tech | Hosted on |
|---|---|---|
| Frontend | React 19, TypeScript, Vite, React Router, TanStack Query | Vercel |
| Backend | Go 1.24 standard library (`net/http`, `crypto/pbkdf2`) + `lib/pq` | Render (free) |
| Database | Postgres with `pg_trgm` | Neon (free) |

The backend has exactly one third-party dependency (decision 13).

### How a key is never sold twice

1. **Reserve** (`POST /api/orders`): one transaction picks free keys with
   `SELECT ... FOR UPDATE SKIP LOCKED`. A buyer racing for the same keys skips
   the rows another buyer has locked, so nobody gets the same key and nobody
   waits on anyone else.
2. **Pay** (`POST /api/orders/{id}/pay`): marks keys sold only if they are still
   reserved for this order and not expired.
3. **Abandoned checkouts:** a reserved key whose 10 minutes have passed counts
   as free again. There is no cleanup job; the next buyer simply reclaims it.
4. **Retries:** an `Idempotency-Key` header makes a double click return the
   same order instead of reserving twice.

Full reasoning: decisions 3, 3a and 28 to 31 in [DECISIONS.md](DECISIONS.md).

## Run locally

Requirements: Go 1.24+, Node 20+, Postgres 14+ with the `pg_trgm` extension available.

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

## Tests

```bash
cd backend
TEST_DATABASE_URL=postgres://postgres@localhost:5432/postgres?sslmode=disable go test -race ./...
```

Each test creates its own throwaway database, so tests never touch your data.
The suite covers search (10 typo and partial-name cases), filters and paging,
the homepage blocks, auth (cookie flags, no email enumeration, sign-in limiter,
JSON-only writes), seeding safety, secret-free error messages and checkout.

The key guarantee has its own tests:

```bash
go test -race -run 'Concurrent|Deadlock|Expired|Reclaimed' -v ./internal/checkout/
```

- 20 buyers race for 1 key (5 rounds): exactly 1 wins, 19 get "sold out".
- 20 buyers race for 5 keys: exactly 5 win, with 5 different keys.
- Carts sharing offers in opposite order never deadlock.
- An abandoned reservation goes to the next buyer, and the first buyer can no
  longer pay for it.

These tests were checked against a broken version: with `FOR UPDATE SKIP
LOCKED` removed, 2 to 4 buyers "won" the single key and the tests failed every
time (decision 29).

The frontend was tested end to end in a real browser (headless Chrome via
Playwright, on desktop and phone sizes) and on the live site. Those runs found
several bugs that unit tests could not, each recorded in DECISIONS.md
(decisions 22, 23, 27 and 30).

## Deploying

1. **Neon:** create a project and copy the **direct** connection string (the
   host without `-pooler`). Our API is one long-running server with a small
   connection pool, which is what direct connections are for. The pooled string
   also works (search sets its options per transaction, and migrations and
   seeding only use transaction-level locks), but direct has fewer moving
   parts. See decision 21.
2. **Render:** New, then Blueprint, pick this repo (it reads `render.yaml`) and
   paste the Neon string into `DATABASE_URL`. The first start migrates and
   seeds the database.
3. **Vercel:** import this repo with Root Directory `frontend`. `vercel.json`
   forwards `/api/*` to the Render URL.

Each push to `main` redeploys both.

## API

| Method | Path | Notes |
|---|---|---|
| GET | `/api/health` | database check |
| GET | `/api/products` | `q, platform, region, min_price, max_price` (cents), `sort, page, page_size` |
| GET | `/api/products/{slug}` | details, offers (in-stock, cheapest first), other editions |
| GET | `/api/filters` | platforms, regions, price range and sort options, with labels |
| GET | `/api/search/suggest?q=` | up to 6 matching games, one row per game |
| GET | `/api/home/banners` | homepage banner slides |
| GET | `/api/home/best-sellers` | top-selling editions, one per game, in stock |
| GET | `/api/home/deals` | biggest discounts, one per game, in stock |
| POST | `/api/auth/signup` | `{email, password}`, sets the session cookie |
| POST | `/api/auth/signin` | `{email, password}`, sets the session cookie |
| POST | `/api/auth/signout` | ends the session |
| GET | `/api/auth/me` | the signed-in user (401 if none) |
| POST | `/api/cart/validate` | `{items: [{offer_id, quantity}]}` -> current prices, stock and problems |
| POST | `/api/orders` | sign-in; `Idempotency-Key` header; reserves keys for 10 minutes |
| POST | `/api/orders/{id}/pay` | sign-in; `{outcome: "success" \| "decline"}`; marks keys sold |
| GET | `/api/orders` | sign-in; order history with keys |
| GET | `/api/orders/{id}` | sign-in; one order (404 if it is not yours) |

Errors always look like `{"error": {"code": "out_of_stock", "message": "..."}}`.
Money is always integer cents in EUR. Every write must send JSON.

## How this was built

Built with an AI coding agent (Claude) under my direction. I set the scope,
the stack and the order of work, approved each plan before code was written
and reviewed every part. The full chat log is part of the submission and shows
each decision as it was made; [DECISIONS.md](DECISIONS.md) is the condensed
version.
