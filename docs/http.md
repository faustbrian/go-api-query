# Conventional HTTP integration

[Documentation index](README.md) · [Repository entry](../README.md)

Import `github.com/faustbrian/go-api-query/v5/adapters/http` with its default
package identifier `apiqueryhttp`. Pass the raw query string and
`schema.Bounds().MaxRequestBytes` (or a stricter positive byte limit) to
`apiqueryhttp.Parse`.
Supported names are `schema_revision`, `fields`, `include`, `filter`, `sort`,
`page[mode]`, `page[size]`, `page[after]`, `page[before]`, and `page[offset]`.

Fields and includes are comma-separated. Sorts are comma-separated and use a
leading `-` for descending order. Filter is strict JSON for `FilterExpr` after
URL decoding. The shared typed-value decoder still accepts extra Value object
members and case aliases; see the existing [JSON wire limits](openrpc.md). Empty
`fields`, `include`, or `sort` is explicitly empty; absence
remains absent.

The parser rejects invalid percent encoding, malformed UTF-8, unknown names,
repeated names (even with equal values), empty list members, invalid integers,
malformed or duplicate JSON members, trailing JSON, and excess bytes. HTTP
servers should also enforce request-line and header limits before calling it.

Example:

```text
schema_revision=orders-v1&fields=id,status&sort=-created_at,id&page%5Bmode%5D=cursor&page%5Bsize%5D=25
```

Compile the returned request with the same schema and request-scoped policy used
by other transports. Cross-transport conformance tests should compare canonical
plans, not raw syntax.

## Bracket filters on existing endpoints

Some endpoints already take `filter[name]=a&filter[name]=b` and report
errors for individual fields. Use `BracketFilters` with that decoded query,
not with a query intended for `Parse`. This does not enable new names in
the strict parser.

```go
filters := apiqueryhttp.BracketFilters(request.URL.Query())
value, shape := filters.Lookup("name") // "b", apiqueryhttp.FilterScalar
```

Check the family with `Shape`: a scalar `filter` key takes precedence.
Even an unknown or incomplete `filter[` key counts as a family. For a
declared member, `filter[name][]` wins over all `filter[name]` values.
Otherwise, the last decoded value wins, even if it is empty.
`filter[name][0]` does not supply `name`.

The view borrows the map without copying it. The HTTP server bounds the
request target. The caller chooses how to handle URL decoding errors;
`URL.Query()` keeps valid pairs and silently drops malformed ones.
The method still owns the field list, value validation, access decisions
and error replies.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
