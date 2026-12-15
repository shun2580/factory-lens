package input

import (
	"slices"
	"strconv"
)

func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func contains(list []string, item string) bool { return slices.Contains(list, item) }
