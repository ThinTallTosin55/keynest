package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"
)

// similarityThreshold is how close a typo must be for pg_trgm's <% operator
// to match. The default (0.6) misses common typos like "witchr" ->
// "The Witcher 3". 0.4 passes our typo test set (catalog_test.go) without
// matching nonsense.
const similarityThreshold = "0.4"

// searchTx runs fn inside a short read-only transaction that first sets the
// similarity threshold with set_config(..., is_local = true), the function
// form of SET LOCAL.
//
// Why a transaction: the threshold is a session setting, and connection
// poolers (like Neon's PgBouncer in transaction mode) can hand each statement
// of a session to a different server connection, so a plain SET may be lost or
// leak to other users. A transaction always stays on one server connection,
// and SET LOCAL ends with it. Search therefore behaves the same on pooled and
// direct connections and never changes state for anyone else.
//
// REPEATABLE READ also gives every query in fn the same snapshot, so the store's
// count query and page query cannot disagree if a key is sold in between.
func searchTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after a successful Commit
	if _, err := tx.ExecContext(ctx,
		`SELECT set_config('pg_trgm.word_similarity_threshold', $1, true)`, similarityThreshold); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// queryBuilder collects positional SQL arguments so WHERE clauses can be built
// up piece by piece without ever putting user input into the SQL text.
type queryBuilder struct {
	where []string
	args  []any
}

// arg stores v and returns its placeholder ($1, $2, ...).
func (b *queryBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}

func (b *queryBuilder) whereSQL() string {
	if len(b.where) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(b.where, " AND ")
}

// normalizeQuery trims, collapses inner whitespace and caps the length, so
// "  elden    ring " and "elden ring" behave the same.
func normalizeQuery(q string) string {
	q = strings.Join(strings.Fields(q), " ")
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	return q
}

// escapeLike makes %, _ and \ in user input literal inside an ILIKE pattern.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// searchClause is the single source of truth for "does this game match the
// query?". The store list and the header suggestions both use it.
//
// It returns a WHERE condition and a relevance expression (higher = better).
//
//   - 3+ characters: a game matches if its title contains the text (partial
//     match, "elden" -> "Elden Ring") OR pg_trgm finds a similar word sequence
//     (typos, "witchr" -> "The Witcher 3"). The `<%` operator is word
//     similarity: it compares the query with the best-matching part of the
//     title, so a short query is not penalised for a long title. Its threshold
//     comes from searchTx, so callers must run the query inside searchTx.
//   - 1-2 characters: trigrams are too short to be meaningful, so we only match
//     titles where a word starts with the text ("ze" -> "Zelda").
//
// Relevance ranks exact prefixes first, then contains-matches, then fuzzy ones.
func searchClause(b *queryBuilder, q string) (cond, relevance string) {
	// Every parameter must appear in cond: the store's count query uses cond
	// without relevance, and Postgres rejects parameters it never sees.
	esc := escapeLike(q)

	if utf8.RuneCountInString(q) < 3 {
		prefix := b.arg(esc + "%")
		wordStart := b.arg("% " + esc + "%")
		cond = fmt.Sprintf("(g.title ILIKE %s OR g.title ILIKE %s)", prefix, wordStart)
		relevance = fmt.Sprintf("(CASE WHEN g.title ILIKE %s THEN 2 ELSE 1 END)", prefix)
		return cond, relevance
	}

	contains := b.arg("%" + esc + "%")
	raw := b.arg(q)
	// %% is a literal % in Sprintf, so "<%%" produces the SQL operator "<%".
	cond = fmt.Sprintf("(g.title ILIKE %s OR %s <%% g.title)", contains, raw)
	relevance = fmt.Sprintf(
		"(CASE WHEN starts_with(lower(g.title), lower(%s)) THEN 2 WHEN g.title ILIKE %s THEN 1 ELSE 0 END + word_similarity(%s, g.title))",
		raw, contains, raw)
	return cond, relevance
}
