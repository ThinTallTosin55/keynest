// Package stock holds the one rule for "can this key be sold right now?".
//
// Every query that counts or picks keys (store prices, product page stock,
// cart validation, checkout's key picker, homepage blocks) uses this constant,
// so they can never disagree. Before, the same condition was copied into five
// queries.
package stock

// FreeKey is the SQL condition, on a keys row aliased "k", for a key that is
// free to sell: available, or reserved by a checkout whose reservation has
// expired (an abandoned cart). Expired reservations are reclaimed lazily by
// this rule, so no cleanup job is needed (DECISIONS.md #3a).
const FreeKey = "(k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now()))"
