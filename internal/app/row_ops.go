package app

// rowOps is the one place that moves or removes a table row.
//
// Five tables (parameters/headers/variables/form, the request field table,
// response fields, assertions, environment variables) each had their own copy
// of this, and one of those copies produced a crash: `for i := range rows`
// fixes the length when the loop starts, so deleting row i mid-loop indexed
// past the end. The layouts differ enough that a shared row *renderer* would be
// mostly parameters, but the index arithmetic is identical everywhere — and it
// is the part that broke. Keeping it here means the next table gets it right by
// construction.
//
// A row is addressed by its index as drawn this frame; a caller collects the
// index that was clicked and applies the operation after the loop.

// rowMoveUp swaps row i with the one above it. It reports whether anything
// moved, so the caller can mark its model dirty only on a real change.
func rowMoveUp[T any](rows []T, i int) bool {
	if i <= 0 || i >= len(rows) {
		return false
	}
	rows[i-1], rows[i] = rows[i], rows[i-1]
	return true
}

// rowMoveDown swaps row i with the one below it.
func rowMoveDown[T any](rows []T, i int) bool {
	if i < 0 || i+1 >= len(rows) {
		return false
	}
	rows[i], rows[i+1] = rows[i+1], rows[i]
	return true
}

// rowDeleteAt removes row i and returns the shorter slice.
//
// It must be called after the render loop, never inside it: removing a row
// while `range` is still walking the original length is what panicked. Passing
// the click index in and applying it afterwards is the whole fix, and doing it
// in one function is what keeps the sixth table from repeating the bug.
func rowDeleteAt[T any](rows []T, i int) []T {
	if i < 0 || i >= len(rows) {
		return rows
	}
	return append(rows[:i], rows[i+1:]...)
}
