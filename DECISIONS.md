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

**7a. Similarity threshold 0.4, set per transaction.** The pg_trgm default
(0.6) missed "witchr" -> "The Witcher 3". 0.4 passes our typo test set without
matching nonsense. Every search runs in a short read-only transaction that
first calls `set_config('pg_trgm.word_similarity_threshold', '0.4', true)`
(the function form of `SET LOCAL`). A transaction always stays on one server
connection, even behind Neon's pooler, and the setting ends with it, so search
works on pooled and direct connections and never leaks state to other
requests. `TestSearchLeavesNoConnectionState` proves both.
Bonus: the store's count and page queries share one REPEATABLE READ snapshot,
so the total always matches the items.
Trade-off: three extra tiny round trips (BEGIN, set_config, COMMIT) per search.
Rejected alternatives: a plain session `SET` (unreliable behind a pooler);
`ALTER DATABASE ... SET` (works, but only for connections opened after the
migration, which forced an awkward "migrate then reconnect" startup);
`word_similarity(q, title) >= 0.4` with no setting at all (simplest, but the
GIN index can no longer be used).

**8. Homepage: one Go service, one module and endpoint per block.** Render
free services sleep separately, so three services would mean three cold
starts. Each block still has its own endpoint, query and frontend loading
state, so one failing block does not break the page.

**9. Page-number pagination with a total count.** Matches Eneba's pager and is
fine at this size. Two queries (count + page) instead of `count(*) OVER ()`,
because the window version returns no total when the page is past the end.
Trade-off: keyset paging would scale better.

**10. Real game titles, generated cover art.** Avoids copyrighted images and
hotlinking. Each game has a `cover_hue`; the frontend draws a gradient cover
with a large monogram (SF6, RDR2). An earlier version printed the full title
on the cover, but the card already shows the title right below it, so the
duplicate looked machine-made.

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
In production I would use pgx (actively maintained, faster, native Postgres
types) and argon2id (memory-hard, so GPU cracking costs far more than with
PBKDF2), or bcrypt as the widely supported fallback. The current choice is
still safe: lib/pq uses parameterised queries and TLS like pgx does, and
PBKDF2-SHA256 at 600,000 iterations with a per-user random salt meets OWASP's
current guidance and is FIPS-approved.

**14. Strip `channel_binding` from the database URL.** Neon adds
`channel_binding=require`, which lib/pq does not understand. The connection
is still TLS (`sslmode=require`) with SCRAM password auth.

**15. Seed automatically only when the database is empty.** Render's free
tier has no shell to run a seed command, so the server seeds on start if
`games` is empty. The emptiness check and the inserts run in one transaction
under an advisory lock, so a restart or redeploy (when Render briefly runs two
instances) can never seed twice or reset data. `TestIfEmptyNeverReseeds`
starts five seeders at once on a seeded database and checks nothing changed.
To reseed on purpose, run `go run ./cmd/reseed -yes`: it wipes everything
(users and orders included) and reseeds in one transaction. Without `-yes` it
only says what it would do. The seed uses a fixed random seed, so every fresh
database gets identical data and bugs are reproducible.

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

**21. Use Neon's direct connection string, not the pooled one.** Our API is
one long-running server with its own pool of at most 10 connections, which is
the case direct connections are made for. Neon's pooler (PgBouncer in
transaction mode) is meant for many short-lived clients such as serverless
functions. It also adds caveats: no session-level `SET`, no session advisory
locks, no `LISTEN`. Our code avoids all of those (search uses `SET LOCAL`,
migrations and seeding use transaction-level advisory locks), so the pooled
string also works, but direct has the fewest moving parts.

**22. Search suggestions: one row per game.** Per-product suggestions let a
game with 7 editions fill all 6 slots ("witchr" showed only Witcher editions).
Each row is now a game, showing its edition count and its cheapest in-stock
price. It links to that cheapest edition, and the product page lets you switch
editions. Trade-off: one click more to reach a specific platform from the
dropdown; the full store results still list every edition.

**23. The store's state lives in the URL.** Filters, sort, search and page are
query parameters (`/store?platform=pc&sort=price_asc&page=2`). Links are
shareable, back/forward work and homepage banners can link to a filtered
store. Each change is built from `window.location.search`, not the params of
the current render: React Router updates the address bar at once but
re-renders a moment later, and our browser test caught a quick second change
dropping the first one.

**24. Frontend fetching with TanStack Query.** Caching, request cancelling
(an outdated suggestion request is aborted when the text changes), and
retries only for network errors and 5xx, never for 4xx, which will not fix
themselves. Suggestions wait 200 ms after the last keystroke.

**25. Auth hardening, kept small.**
- Unknown email and wrong password return the same 401 message, and an
  unknown email is checked against a dummy hash so both take the same time.
  Neither the message nor the timing reveals which emails have accounts.
- After 5 failed sign-ins an email is blocked for 15 minutes. Keyed by email,
  not IP, because the client IP behind Vercel and Render comes from a header a
  caller can fake. In memory, which suits one Render instance; several
  instances would need Postgres or Redis. Trade-off: someone can lock a known
  email out for 15 minutes.
- Every write must be `application/json` (415 otherwise). This is CSRF
  defence on top of SameSite=Lax: an HTML form on another site cannot send
  JSON, and a script would need a CORS preflight we never approve.
- `?next=` after sign-in only accepts paths on our own site, so it cannot be
  used as an open redirect.
- Sign-out also clears cached orders in the browser, so the next person on a
  shared computer never sees them.

**26. PBKDF2 cost on Render.** One 600,000-iteration hash takes about 135 ms
on the dev machine and may take around a second on Render's small free CPU.
Only sign-up and sign-in pay it, not normal requests. Tests lower the
iterations for speed; `TestRealIterations` still runs the production value.

**27. Cart details.** The browser cart keeps only `{offer_id, quantity}` and
is re-validated by the API on every view, so prices and stock are always
current. When read back from localStorage, each item is rebuilt with only
those two fields: our browser test put a fake `price_cents` in storage, and
since the API rejects unknown fields, the whole cart failed until we
sanitised it. (It could never change a price; the API ignores client prices.)
Duplicate offers are merged and lines are sorted by offer id on the server,
which checkout relies on to lock keys in a fixed order.

**28. Checkout flow.**
- Opening checkout reserves the keys and shows a 10-minute countdown, so the
  reservation in decision 3 is visible to the buyer, as on real key shops.
- The order's `expires_at` and each key's `reserved_until` both come from
  the database's `now()`. One clock, so app-server clock drift cannot open a
  gap between "expired" for the order and "expired" for its keys.
- Cart lines are processed in offer-id order, so two buyers whose carts share
  offers always lock keys in the same order and cannot deadlock
  (`TestOverlappingCartsDoNotDeadlock`).
- `/pay` locks the order row first, so two payments for one order run one at
  a time. It marks keys sold only if they are still reserved for this order's
  items and not expired; if any were reclaimed, the counts differ and the
  payment is refused (`reservation_lost`).
- A decline returns 402 and frees the keys at once. Someone else's order
  returns 404, not 403, so the API does not confirm it exists.
- A pending order past its expiry is shown as "expired" when read, because
  with lazy reclaiming nothing updates the row until someone pays.
- The browser sends `expected_total_cents`; if prices changed, checkout
  refuses (409 `price_changed`) instead of charging a different amount.

**29. The concurrency test is proven to catch the bug.** We temporarily
removed `FOR UPDATE SKIP LOCKED`: in three runs, 2 to 4 of the 20 buyers
"won" the single key and the test failed every time. With the lock back,
exactly 1 wins in every round. The checkout tests also pass under Go's race
detector (`go test -race`).

**30. After a refresh, the reservation drives the checkout page.** Our
browser test found that refreshing checkout showed "items sold out": the
cart check counted the buyer's own reserved key as taken. Now, if this tab
already holds a confirmed reservation for the cart, the page replays it (same
idempotency key, same order) instead of waiting for the cart check, and the
summary shows the server's reserved snapshot. "Confirmed" is recorded only
after the server answers, because React renders twice in development and the
second render must not skip the cart and price checks.

**31. Known limits, accepted for this scope.**
- Under heavy contention, a buyer can be told "sold out" while the last key is
  briefly locked by another buyer whose checkout then fails. SKIP LOCKED
  trades this rare false "sold out" for never making buyers wait on each
  other. A retry or a waitlist would fix it.
- A replayed idempotency key returns the original order even if the request
  body differs. Stripe-style APIs compare a hash of the body and return 422;
  we left that out.
- Expired `pending` orders keep their row; only reads report them as expired.

**32. Never log the database URL.** Go's `url.Parse` quotes the whole input
in its error, so a malformed `DATABASE_URL` printed the Neon password into
Render's logs. Even the parser's inner detail can echo part of the password
(`invalid URL escape "%zz"`). `db.Open` now returns a fixed message that says
what to check and never includes the URL or the parser's text;
`TestBadURLDoesNotLeakSecrets` covers five malformed URLs. Connection
failures still name the host and port, which are not secret. The test
helper got the same fix.

**33. Production API address.** Render named the service
`keynest-api-gp7a.onrender.com` (the plain name was taken), so `vercel.json`
forwards `/api/*` there.

**34. One shared rule for "free key".** The condition "available, or reserved
with an expired reservation" had been copied into five queries (store price,
product page stock, cart, checkout's key picker and now the homepage). It now
lives in one constant, `stock.FreeKey`, so those places cannot drift apart.
The full test suite passed unchanged after the refactor.

**35. Homepage blocks.**
- Three endpoints (`/api/home/banners`, `/best-sellers`, `/deals`), each
  with its own SQL query. The frontend loads each one separately, with its own
  skeleton and retry. A browser test forced the deals endpoint to fail: the banner and
  best sellers still rendered, and deals showed its own error.
- Best sellers: units sold in paid orders over the last 90 days (long enough
  to keep the seeded 60-day history in range), one edition per game, in stock
  only.
- Deals: biggest discount, one per game, counted only when the discounted
  offer is also the product's cheapest in-stock offer. Otherwise a deal card
  could show a price the product page does not lead with; a test checks every
  deal against its product page.
- Rows scroll sideways (one row per block, like Eneba) instead of wrapping,
  so 8 cards never leave a ragged half row.
- The banner rotates every 7 seconds, pauses on hover or keyboard focus, and
  does not rotate at all for people who ask their system for reduced motion.
  Banner links come from the database, so only paths on our own site are
  followed.

**36. Compact mobile header.** On phones the logo and nav share one row
and search goes full width below. Cart and sign-out show as icons there, with
`aria-label`s so screen readers still hear "Cart, 1 item" and "Sign out". A
browser test checks the header stays on one row signed in and signed out,
with no sideways scrolling at 390 px.

**37. Live testing limits.** On the public site the agent tested store,
search, filters, product page, cart and the guest redirect itself. It does
not type passwords or card numbers into a production site, even test ones,
so sign-up and both test payments on the live site were done by hand (a
decline, then a successful payment). The agent then checked the result in the
same tab: the requests ran in the expected order (reserve, pay and decline,
reserve again, pay), order history shows one Declined order without a key and
one Paid order with its key, and the deployed code sends only `{outcome}` to
`/pay`. The same flows run automatically against a local build in the browser
tests.

**38. Missing script files return 404, not the app's HTML.** The SPA
fallback in `vercel.json` sent every unknown path to `index.html`, including
`/assets/*`. A tab opened before a deploy asks for its old, now-deleted
script file and got HTML with status 200, which fails in a confusing way. The
fallback now skips `/assets/`, so a missing file is an honest 404. Found while
checking the live site from a tab that was open across a deploy.

**39. Deploy order.** Vercel and Render redeploy separately, and Vercel is
usually faster, so for a minute or two a new frontend can call endpoints the
old API does not have yet. This happened once on the live site: each homepage
block showed its own "Try again" box and a reload fixed it. Accepted for a
demo; a real setup would deploy the API first, or keep new endpoints
backwards compatible.
