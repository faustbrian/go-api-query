# Legacy JSON-RPC list profile

[Documentation index](README.md) · [Repository entry](../README.md)

`github.com/faustbrian/go-api-query/v5/adapters/legacylist` (package
`apiquerylegacylist`) parses the list grammar that Laravel-era JSON-RPC methods
expose, so migrated services keep their wire contract without each keeping a
copy of the parser. New methods should declare a schema and use
`adapters/jsonrpc` with authenticated cursors instead.

## Contents

- [Request members](#request-members)
- [Cursors and links](#cursors-and-links)
- [Errors](#errors)
- [Authorization boundary](#authorization-boundary)
- [Method policies](#method-policies)

## Request members

Declare what one method accepts in a `Profile`, then parse the raw `filters`
and `sorts` members of the params object:

```json
{
  "filters": {
    "self": [
      {"attribute": "status", "operator": "in", "value": ["delivered"]},
      {"attribute": "name", "operator": "not_like", "value": "test%", "boolean": "or"}
    ],
    "vendor": [{"attribute": "slug", "operator": "equals", "value": "posti"}]
  },
  "sorts": {"self": [{"attribute": "created_at", "direction": "desc"}]},
  "page": {"size": 25, "cursor": "eyJpZCI6MTAsIl9wb2ludHNUb05leHRJdGVtcyI6dHJ1ZX0"}
}
```

- Filters and sorts are objects keyed by resource name. Each resource holds an
  array of entries. Absent members and null resource arrays are empty. The
  [method policy](#method-policies) decides how to read an explicit null.
- Operators are the fourteen long names `equals`, `not_equals`,
  `greater_than`, `greater_than_or_equal_to`, `less_than`,
  `less_than_or_equal_to`, `like`, `not_like`, `in`, `not_in`, `between`,
  `not_between`, `is_null` and `is_not_null`, matched case-sensitively.
- `boolean` is `and` or `or`; absent, empty or `null` means `and`.
- `direction` is `asc` or `desc` and has no default.
- `value` is returned as exact JSON bytes. `Filter.ValidateValue` checks the
  arity that `in`, `not_in`, `between` and `not_between` need; value typing
  stays with the method.
- `Profile.MaxBytes` bounds each raw member before decoding.

Page size, sparse `fields` and `relationships` differ between the existing
methods, so the profile leaves them to the caller.

## Cursors and links

Cursors use Laravel `CursorPaginator` encoding: one JSON object of the sort
values of the boundary item, followed by a boolean `_pointsToNextItems`, in
unpadded Base64url.

- `DecodeCursor` requires that boolean exactly once, at least one other
  parameter, unique non-empty names and nothing after the object. It keeps the
  parameter order and exact value bytes.
- `Cursor.Values` returns the values in the requested sort order only when the
  cursor holds exactly those parameters.
- `EncodeCursor` writes the parameters in order and the direction last.
- `Page.Links` applies the paginator rules. `self` re-encodes the request
  cursor. With items, `prev` points back from the first item when the request
  cursor points forward or more items remain, and `next` points forward from
  the last item when more items remain or the request cursor points backward.
  An empty `Links` means the method omits page metadata. `Links` marshals as
  `{"self", "prev", "next"}`.

## Errors

Every rejected parameter is an `*Error` wrapping `ErrInvalid`. `Kind` says what
failed (`KindShape`, `KindResource`, `KindAttribute`, `KindOperator`,
`KindBoolean`, `KindDirection`, `KindValue`), `Pointer` where, `Unknown` the
rejected client name and `Allowed` the declared alternatives. Methods map these
to their own legacy error documents. `Error()` never repeats client input.
Cursor and profile failures are `ErrInvalidCursor` and `ErrInvalidProfile`.

## Authorization boundary

A declared attribute only says the method can filter or sort by it. Parsing
grants nothing: tenant scoping, per-caller field policy and record visibility
stay in the method and its store. Cursors are neither signed nor encrypted.
Treat every decoded value as client input, bind it as a query parameter, and
never put secrets or authorization state in a cursor.

## Method policies

Call each parser where the existing method checks that member. For example,
one method checks pagination before filters and another checks it afterwards.
A missing member is empty. Choose the options that match each method:

| Contract | Profile settings | Effect |
|---|---|---|
| Location | Default (`Reject`) | Check known filter groups before reporting an unknown resource. For sorts, report the unknown resource first. |
| Track | `Undeclared: CheckShape, PreserveBoolean: true` | Decode all groups before checking declared names. An unknown resource with an invalid shape rejects the member. Valid undeclared groups do not add terms. The application still interprets the boolean. |
| Postal locations | `Undeclared: Ignore, RejectNull: true, CheckValueArity: true` | Decode only declared groups. Reject an explicit null filters object. Check each value before the next filter. |

For a rejected resource the parser reports the first unknown key in lexical
order. It never uses map iteration order to select an error. For declared
resources, order follows the profile and then each array. Keep public error
messages and the order of validation between members in the method.

By default, parsing checks names and keywords without checking value arity.
A method can call `Filter.ValidateValue` later. Set `CheckValueArity` when
the first invalid range or list must win over an unknown attribute in a later
entry. A `KindValue` error includes `Operator` to distinguish the two error
responses. Type checking remains with the method.

### Existing page formats

- **Cursors are strict.** The direction member is required, as in Location and
  Postal (Track defaulted it to `false`), and duplicate names are rejected
  (Postal kept the last). Value types such as Track's and Postal's strings stay
  method checks.
- **Encoding uses `encoding/json` escaping.** PHP's `json_encode` escapes `/`
  and non-ASCII characters, so cursor bytes can differ from ones Laravel
  issued. Clients treat cursors as opaque and both forms decode.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
