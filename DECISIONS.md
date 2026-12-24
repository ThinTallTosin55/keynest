# Decisions

Every scope and architecture decision, with the reason. Newest decisions are
added at the bottom. "Trade-off" lines say what we gave up.

## Scope

**S1. A few features done deeply.** Store, search, product page, checkout,
auth and a data-driven homepage. The assignment says depth beats breadth.

**S2. Out of scope:** reviews, wishlists, admin panel, real payments, emails,
search aliases (e.g. "gta" for Grand Theft Auto). Listed in the README.

**S3. Priority if time runs short:** checkout and the concurrency test first,
visual polish last. Checkout correctness is the hardest part to fake.

## Architecture

**1. Product = game + platform + region.** Eneba lists "Elden Ring PC Steam
GLOBAL" and "Elden Ring PS5 EUROPE" as separate items, so we do too. A `games`
row holds shared details; a `products` row is the sellable edition.
40 games give 144 products.

**2. Store price = cheapest offer that still has keys.** Price filter and
price sort use this number, so the store never shows a price nobody can buy.

**3. Two-step checkout with a reservation.** `POST /orders` locks free keys
with `SELECT ... FOR UPDATE SKIP LOCKED`, marks them reserved for 10 minutes
and creates a pending order. `POST /orders/{id}/pay` marks them sold.
An idempotency key stops a double click from creating two orders.
Trade-off: more code than one transaction, but it matches how real payment
providers work (reserve, then confirm).

**3a. Expired reservations are reclaimed lazily, no background job.** A key
is free if `status = 'available'` OR (`status = 'reserved'` AND
`reserved_until < now()`). `/pay` checks the reservation is still valid and
still belongs to this order before marking keys sold. Trade-off: stale
`reserved` rows stay in the table until someone picks them, which is harmless
because every query uses the same "free key" rule.

**4. Cart lives in the browser (localStorage).** Guests can fill a cart and
sign in only at checkout. The server re-checks prices and stock and never
trusts cart prices. Trade-off: the cart does not sync across devices.

**5. Card data never leaves the browser.** The form validates format (Luhn,
expiry, CVC) and sends only a simulated outcome (`success` or `decline`).
One test card number triggers a decline.

**6. Sessions, not JWT.** Random token in an httpOnly cookie; only its
SHA-256 hash is stored. Sign-out really ends the session. Trade-off: one DB
lookup per signed-in request.

**7. Search with pg_trgm.** GIN trigram index on `games.title`. A game
matches if the title contains the query (partial names) or the `<%`
word-similarity operator matches (typos). Queries under 3 characters use a
word-prefix match because trigrams are meaningless that short. One function
(`catalog.searchClause`) powers both the store and the header suggestions.

**7a. Similarity threshold 0.4, set on the database.** The pg_trgm default
(0.6) missed "witchr" -> "The Witcher 3". 0.4 passes our typo test set without
matching nonsense. Set with `ALTER DATABASE` (migration 002) rather than per
session, so it also works behind Neon's connection pooler. The server
therefore migrates on one connection pool and serves on a fresh one, because
the setting only applies to new connections.

**8. Homepage: one Go service, one module and endpoint per block.** Render
free services sleep separately, so three services would mean three cold
starts. Each block still has its own endpoint, query and frontend loading
state, so one failing block does not break the page.

**9. Page-number pagination with a total count.** Matches Eneba's pager and is
fine at this size. Two queries (count + page) instead of `count(*) OVER ()`,
because the window version returns no total when the page is past the end.
Trade-off: keyset paging would scale better.

**10. Real game titles, generated cover art.** Avoids copyrighted images and
hotlinking. Each game has a `cover_hue`; the frontend draws a gradient cover.

**11. Keys stored as plain text.** Demo shortcut. Production would encrypt
them at rest.

**12. Cold starts.** Render free tier sleeps after ~15 min idle and takes up
to a minute to wake. The frontend will show a "waking up the server" state.

**13. Standard library first: no chi, no pgx, no bcrypt.** The coding
workspace could not reach `golang.org`, which pgx and bcrypt depend on. We
switched to options that are also simpler to explain:
- Router: Go 1.22+ `net/http` supports `GET /api/products/{slug}` patterns.
- Passwords: Go 1.24's `crypto/pbkdf2`, PBKDF2-HMAC-SHA256, 600,000
  iterations (OWASP's current recommendation for PBKDF2).
- Driver: `github.com/lib/pq`, zero dependencies, supports SCRAM auth (Neon)
  and `FOR UPDATE SKIP LOCKED`.
Result: the backend has exactly one third-party dependency.
Trade-off: pgx is faster and better maintained than lib/pq. At our scale it
makes no difference.

**14. Strip `channel_binding` from the database URL.** Neon adds
`channel_binding=require`, which lib/pq does not understand. The connection
is still TLS (`sslmode=require`) with SCRAM password auth.

**15. Seed automatically when the catalog is empty.** Render's free tier has
no shell to run a seed command. The seed uses a fixed random seed, so every
fresh database gets identical data and bugs are reproducible.

**16. Best sellers come from real paid orders.** The seed creates 120 past
orders from a locked "sales history" account (its password hash can never
match). Best sellers is then the same SQL that counts real checkouts.

**17. Money is integer cents (EUR).** Never floats. The API takes and returns
cents; the frontend formats them.

**18. Display labels come from the API.** Platform, region and sort labels are
returned by `/api/filters` and on each product, so the frontend hardcodes none
of them.

**19. Branding.** Eneba-style layout and flow, but our own name (KeyNest),
logo and colours. A banner on every page says "Demo project for the Eneba
internship. Not affiliated with Eneba."

**20. Timeline.** Build finished by Tue 22 Dec evening; the remaining days are
for review, testing and polish before the 27 Dec deadline.
