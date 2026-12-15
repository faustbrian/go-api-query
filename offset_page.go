package apiquery

import "errors"

// ErrOffsetPageInconsistent reports that BuildOffsetPage received more rows
// than its total leaves after the offset. That is a server-side snapshot
// error, such as counting and fetching in different transactions, not a
// client request error, so it is not a *Violations.
var ErrOffsetPageInconsistent = errors.New("offset page rows exceed the remaining total")

// OffsetPageMeta reports the position of one offset page. Size and Offset echo
// the compiled plan; Total and HasNext come from the application's count.
type OffsetPageMeta struct {
	// Size is the plan's page size, not the number of returned items.
	Size int `json:"size"`
	// Offset is the plan's zero-based offset.
	Offset int `json:"offset"`
	// Total is the application-supplied count of all matching rows.
	Total int `json:"total"`
	// HasNext reports whether Total counts rows after the returned items.
	HasNext bool `json:"has_next"`
}

// OffsetPage is the response envelope for offset pagination. Its JSON form is
// {"items": [...], "page": {"size", "offset", "total", "has_next"}}, beside
// the cursor package's Page envelope.
type OffsetPage[T any] struct {
	// Items is a shallow slice snapshot in application-provided order; it
	// encodes as [] rather than null when empty.
	Items []T `json:"items"`
	// Meta records the plan's page position and the application's total.
	Meta OffsetPageMeta `json:"page"`
}

// BuildOffsetPage builds the response for a plan compiled in PageOffset mode
// from the rows the application fetched with LIMIT Size OFFSET Offset and the
// total it counted with the same predicates. It neither queries nor sorts.
// HasNext is true when total counts rows past Offset+len(items).
//
// The rows and the total must come from one snapshot: select count(*) OVER ()
// beside the page rows, or run both statements in one REPEATABLE READ
// transaction. Separate statements can see different data, and the envelope
// would then report a total that does not match its rows.
//
// A nil plan, a plan in another page mode, more items than the page size or a
// negative total return the zero OffsetPage and *Violations. A nonempty page
// with more items than the total leaves after Offset returns the zero
// OffsetPage and ErrOffsetPageInconsistent. An empty page past the total is
// valid and has HasNext false. The item copy is shallow.
func BuildOffsetPage[T any](plan *Plan, items []T, total int) (OffsetPage[T], error) {
	collector := violationCollector{}
	if plan == nil {
		collector.add(CodeInvalidElement, "plan", "plan is required")
		return OffsetPage[T]{}, collector.err()
	}
	page := plan.Page()
	if page.Mode != PageOffset {
		collector.add(CodeUnsupported, "page.mode", "plan is not in offset pagination mode")
		return OffsetPage[T]{}, collector.err()
	}
	if len(items) > page.Size {
		collector.add(CodeLimitExceeded, "items", "items exceed the page size")
	}
	// Subtract instead of adding so a large offset cannot overflow.
	remaining := total - page.Offset
	if total < 0 {
		collector.add(CodeInvalidElement, "total", "total must not be negative")
	}
	if err := collector.err(); err != nil {
		return OffsetPage[T]{}, err
	}
	if len(items) > 0 && len(items) > remaining {
		return OffsetPage[T]{}, ErrOffsetPageInconsistent
	}
	return OffsetPage[T]{
		Items: append(make([]T, 0, len(items)), items...),
		Meta: OffsetPageMeta{
			Size: page.Size, Offset: page.Offset, Total: total,
			HasNext: len(items) < remaining,
		},
	}, nil
}
