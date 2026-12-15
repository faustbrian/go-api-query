# Cursor protocol and rotation

[Documentation index](README.md) · [Repository entry](../README.md)

Cursor pagination requires an exact total order. Declare one stable unique
tie-breaker and fixed null ordering. The compiler appends the tie-breaker when a
request omits it. Storage reads fetch `page size + 1` rows to determine the next
boundary and return items in canonical order even for backward traversal.

`cursor.Payload` binds schema revision, traversal direction, exact ordered sort
terms, one typed position per term, expiration, and an optional policy identity.
`NullValue` represents a null position. The encrypted wire payload additionally
binds the cursor protocol version and key ID as authenticated data.

Pass the `*cursor.Codec` as `CompileOptions.CursorDecoder`. When `after` or
`before` is present, compilation authenticates and decodes it against the final
schema revision and total sort order. Failures become a sanitized
`cursor_failure`; successful plans erase the raw token and retain bounded typed
`Plan.Cursor` state. Canonical output hashes that state so randomized encryption
nonces do not break cache equivalence or expose positions.

Use a random 32-byte secret per key. Rotate atomically:

1. Activate the new key and retain the old key for decoding.
2. Issue only new-key cursors for at least the maximum TTL.
3. Retire the old key after every old cursor has expired.

Key IDs are public routing metadata and must not contain secrets. Changing the
schema, sort, or cursor version causes a stable rejection. Use `ReplayStore`
only when one-time consumption is required. It receives the request context,
token fingerprint, and expiry, not plaintext. It must atomically consume
fingerprints, honor cancellation, remain safe for concurrent calls, and expire
retained state. Returning `true` is the consumption commit point: a concurrent
cancellation does not turn an accepted token into an ambiguous failed decode.

`NewCodec` borrows its `Keyring`, clock, and replay store for the codec's
lifetime. Callers must keep those collaborators valid and concurrency safe.
The codec invokes replay storage concurrently and passes through cancellation;
a shared keyring may be rotated concurrently and each operation observes its
current key snapshot. Cursor nonces always come directly from
`crypto/rand.Reader`; v5 removed the deprecated `Config.Random` and
`Config.ReplayGuard` fields, so migrate replay callbacks to `Config.ReplayStore`.
`DecodeContext` is the context-aware direct decode entry point. `Decode` uses a
background context only when replay storage is absent and otherwise fails
closed with `ErrInvalid`. `SetClock` atomically replaces the borrowed clock.

For forward reads, compare lexicographically *after* the decoded positions. For
backward reads, invert comparisons and database directions, fetch one extra,
then reverse results back to canonical response order. Mixed directions and
null ordering require explicit application-owned seek variants. Never splice a
decoded position into SQL.

The codec authenticates the policy text but does not compare it with an expected
application policy identity. Replay acceptance is not rolled back if later core
compilation rejects the decoded state or another request component. Cancellation
is checked at decode entry and before the store, not continuously. An operation
which copied a key before retirement can finish using that key.

`BuildPage` shallow-copies the items slice without sorting/reversing it and emits
a backward cursor from the first item only
when a previous page exists, and a forward cursor from the last item only when a
next page exists. Empty, first, and last pages have explicit booleans and omit
unavailable cursors.

`ExampleCodec` in `cursor/example_pgx_test.go` serves keyset pages from
PostgreSQL with pgx end to end: it compiles the request with the codec as the
cursor decoder, binds the decoded positions to a row-value seek predicate,
fetches one extra row to learn whether a next page exists, and encodes the
next cursor with `BuildPage`. Cursors stay encrypted and authenticated, so
clients cannot read or forge positions, and a rejected cursor fails the
request rather than falling back to the first page.
The example's row-value seek predicate, `(created_at, id) > ($1, $2)`, is
valid only when every sort term has the same direction and every sort column
is `NOT NULL`; mixed directions or nullable columns need an expanded `OR`
predicate.

See the consistency limits in [the security model](../SECURITY.md).

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
