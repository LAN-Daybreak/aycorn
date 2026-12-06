package services

import "github.com/waseem-polus/aycorn/server/internal/models"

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

func runBulk(ids []int, fn func([]int) (int, error)) (models.BulkResult, error) {
	ids = dedupeInts(ids)
	if len(ids) == 0 {
		return models.BulkResult{}, nil
	}
	affected, err := fn(ids)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{Success: affected, Skipped: len(ids) - affected}, nil
}

func filterWhitelisted(changes map[string]any, whitelist map[string]string) map[string]any {
	filtered := map[string]any{}
	for jsonKey, dbCol := range whitelist {
		if v, ok := changes[jsonKey]; ok {
			filtered[dbCol] = v
		}
	}
	return filtered
}

func isPermutation(ids, expected []int) bool {
	if len(ids) != len(expected) {
		return false
	}
	remaining := make(map[int]struct{}, len(expected))
	for _, id := range expected {
		remaining[id] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := remaining[id]; !ok {
			return false
		}
		delete(remaining, id)
	}
	return len(remaining) == 0
}
