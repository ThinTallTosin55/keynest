-- KeyNest schema. Money is always integer cents (EUR). Enum-like columns use
-- TEXT + CHECK instead of Postgres ENUM types so they are easy to extend.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Auth ----------------------------------------------------------------------

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- We store only a SHA-256 hash of the session token, so a leaked database
-- does not hand out working sessions.
CREATE TABLE sessions (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- Catalog -------------------------------------------------------------------

-- A game holds the details shared by every edition (title, description...).
CREATE TABLE games (
    id           BIGSERIAL PRIMARY KEY,
    slug         TEXT NOT NULL UNIQUE,
    title        TEXT NOT NULL,
    description  TEXT NOT NULL,
    genre        TEXT NOT NULL,
    publisher    TEXT NOT NULL,
    release_date DATE NOT NULL,
    cover_hue    SMALLINT NOT NULL CHECK (cover_hue BETWEEN 0 AND 359)
);

-- Trigram index for typo-tolerant search. pg_trgm lowercases trigrams itself,
-- so the index works for case-insensitive matching without lower().
CREATE INDEX games_title_trgm_idx ON games USING gin (title gin_trgm_ops);

-- A product is the sellable thing: one game on one platform in one region,
-- like Eneba's "Elden Ring PC Steam Key GLOBAL".
CREATE TABLE products (
    id         BIGSERIAL PRIMARY KEY,
    game_id    BIGINT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    slug       TEXT NOT NULL UNIQUE,
    platform   TEXT NOT NULL CHECK (platform IN ('pc', 'playstation', 'xbox', 'nintendo')),
    region     TEXT NOT NULL CHECK (region IN ('global', 'europe', 'north_america', 'united_kingdom')),
    activation TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (game_id, platform, region)
);
CREATE INDEX products_platform_idx ON products (platform);
CREATE INDEX products_region_idx ON products (region);

CREATE TABLE sellers (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    rating     NUMERIC(2,1) NOT NULL CHECK (rating BETWEEN 0 AND 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One seller's listing for one product. original_price_cents is set when the
-- offer is discounted; the deals block reads it.
CREATE TABLE offers (
    id                   BIGSERIAL PRIMARY KEY,
    product_id           BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    seller_id            BIGINT NOT NULL REFERENCES sellers(id) ON DELETE CASCADE,
    price_cents          INTEGER NOT NULL CHECK (price_cents > 0),
    original_price_cents INTEGER CHECK (original_price_cents IS NULL OR original_price_cents > price_cents),
    UNIQUE (product_id, seller_id)
);
CREATE INDEX offers_product_idx ON offers (product_id, price_cents);

-- Orders --------------------------------------------------------------------

CREATE TABLE orders (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status          TEXT NOT NULL CHECK (status IN ('pending', 'paid', 'failed', 'expired')),
    total_cents     INTEGER NOT NULL CHECK (total_cents >= 0),
    idempotency_key TEXT NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    paid_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- A double click sends the same key twice; this makes the second insert fail
    -- so we can return the first order instead of creating another.
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX orders_user_idx ON orders (user_id, created_at DESC);

-- Snapshot columns keep order history correct even if the catalog changes later.
CREATE TABLE order_items (
    id               BIGSERIAL PRIMARY KEY,
    order_id         BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    offer_id         BIGINT NOT NULL REFERENCES offers(id),
    product_id       BIGINT NOT NULL REFERENCES products(id),
    quantity         INTEGER NOT NULL CHECK (quantity BETWEEN 1 AND 10),
    unit_price_cents INTEGER NOT NULL CHECK (unit_price_cents > 0),
    title            TEXT NOT NULL,
    platform         TEXT NOT NULL,
    region           TEXT NOT NULL,
    seller_name      TEXT NOT NULL
);
CREATE INDEX order_items_order_idx ON order_items (order_id);
CREATE INDEX order_items_product_idx ON order_items (product_id);

-- Digital keys ----------------------------------------------------------------

-- A key is free to sell when status = 'available', OR when it is 'reserved'
-- but reserved_until is in the past (an abandoned checkout). There is no
-- background job: expired reservations are reclaimed lazily when keys are picked.
CREATE TABLE keys (
    id             BIGSERIAL PRIMARY KEY,
    offer_id       BIGINT NOT NULL REFERENCES offers(id) ON DELETE CASCADE,
    code           TEXT NOT NULL UNIQUE,
    status         TEXT NOT NULL DEFAULT 'available' CHECK (status IN ('available', 'reserved', 'sold')),
    reserved_until TIMESTAMPTZ,
    order_item_id  BIGINT REFERENCES order_items(id),
    CHECK (
        (status = 'available' AND order_item_id IS NULL AND reserved_until IS NULL) OR
        (status = 'reserved'  AND order_item_id IS NOT NULL AND reserved_until IS NOT NULL) OR
        (status = 'sold'      AND order_item_id IS NOT NULL)
    )
);
-- Only unsold keys are ever searched for, so a partial index keeps picking fast.
CREATE INDEX keys_unsold_idx ON keys (offer_id, id) WHERE status <> 'sold';
CREATE INDEX keys_order_item_idx ON keys (order_item_id);

-- Homepage ------------------------------------------------------------------

CREATE TABLE banners (
    id         BIGSERIAL PRIMARY KEY,
    title      TEXT NOT NULL,
    subtitle   TEXT NOT NULL,
    cta_label  TEXT NOT NULL,
    link       TEXT NOT NULL,
    hue        SMALLINT NOT NULL CHECK (hue BETWEEN 0 AND 359),
    sort_order INTEGER NOT NULL DEFAULT 0,
    active     BOOLEAN NOT NULL DEFAULT true
);
