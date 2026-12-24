-- pg_trgm's word similarity threshold decides how "close" a typo must be for
-- the <% operator to match. The default (0.6) misses common typos like
-- "witchr" -> "The Witcher 3". 0.4 was chosen by testing typical typos against
-- the catalog (see catalog/search_test.go).
--
-- Setting it on the database (not per session) means it also works behind
-- Neon's connection pooler, where per-session SET commands are not reliable.
-- It applies to connections opened after this runs.
DO $$
BEGIN
    EXECUTE format('ALTER DATABASE %I SET pg_trgm.word_similarity_threshold = 0.4', current_database());
END
$$;
