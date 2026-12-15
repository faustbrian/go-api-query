package apiquery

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
// A nil plan, a plan in another page mode, more items than the page size, a
// negative total, or a total below Offset+len(items) for a nonempty page return
// the zero OffsetPage and *Violations. An empty page past the total, as after
// rows were deleted, is valid and has HasNext false. The item copy is shallow.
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
	switch {
	case total < 0:
		collector.add(CodeInvalidElement, "total", "total must not be negative")
	case len(items) > 0 && len(items) > remaining:
		collector.add(CodeConflict, "total", "total is below the returned items")
	}
	if err := collector.err(); err != nil {
		return OffsetPage[T]{}, err
	}
	return OffsetPage[T]{
		Items: append(make([]T, 0, len(items)), items...),
		Meta: OffsetPageMeta{
			Size: page.Size, Offset: page.Offset, Total: total,
			HasNext: len(items) < remaining,
		},
	}, nil
}
