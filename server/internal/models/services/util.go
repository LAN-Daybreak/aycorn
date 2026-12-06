package services

import "errors"

// MaxBulkItems bounds the number of IDs accepted by any bulk or reorder
// endpoint, keeping parameterized SQL queries safely under SQLite's bind-limit
// and bounding per-request work.
const MaxBulkItems = 500

// ErrBulkLimitExceeded is returned when a bulk or reorder operation receives
// more than MaxBulkItems items.
var ErrBulkLimitExceeded = errors.New("bulk operation exceeds the maximum of 500 items")

func checkBulkLimit(n int) error {
	if n > MaxBulkItems {
		return ErrBulkLimitExceeded
	}
	return nil
}

// dedupeInts returns ids with duplicates removed, preserving first-seen order.
// Bulk endpoints receive raw client ID lists; deduping here keeps BulkResult
// counts honest (otherwise a duplicated or non-existent ID inflates `failed`
// and the UI tells the user to retry forever).
func dedupeInts(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
