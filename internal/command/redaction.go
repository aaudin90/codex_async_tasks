package command

import "strings"

const redactionMask = "[REDACTED]"

func sensitiveValues(environment []string) []string {
	var values []string
	for _, entry := range environment {
		name, value, ok := strings.Cut(entry, "=")
		if ok && value != "" && sensitiveName(name) {
			values = append(values, value)
		}
	}
	return values
}

func sensitiveName(name string) bool {
	name = strings.ToUpper(name)
	if base := strings.TrimRight(name, "0123456789"); len(base) < len(name) {
		name = strings.TrimSuffix(base, "_")
	}
	name = strings.TrimSuffix(name, "_LOCAL")
	suffixes := []string{
		"TOKEN", "SECRET", "PASSWORD", "PASSWD", "API_KEY", "APIKEY", "PRIVATE_KEY", "ACCESS_KEY",
		"DATABASE_URL", "REDIS_URL",
	}
	for _, suffix := range suffixes {
		if name == suffix || strings.HasSuffix(name, "_"+suffix) {
			return true
		}
	}
	return false
}

func secretMatches(raw string, values []string, limit int) []int {
	// Collect matches before replacing anything so overlapping secrets stay covered.
	ends := make([]int, limit)
	for _, value := range values {
		markMatches(raw, value, ends)
	}
	return ends
}

func renderRedactions(raw string, ends []int, boundary, covered int) (string, int) {
	limit := boundary
	if boundary < len(ends) && ends[boundary] != 0 {
		// A complete match can be emitted even if it starts with the pending suffix.
		limit++
	}
	var result strings.Builder
	index := 0
	for index < limit {
		if ends[index] == 0 {
			result.WriteByte(raw[index])
			index++
			continue
		}
		if index != 0 || covered == 0 {
			result.WriteString(redactionMask)
		}
		index = skipMatch(ends, index)
	}
	return result.String(), max(0, index-boundary)
}

func markMatches(raw, value string, ends []int) {
	for offset := 0; offset < len(ends); {
		relative := strings.Index(raw[offset:], value)
		if relative < 0 {
			return
		}
		start := offset + relative
		if start >= len(ends) {
			return
		}
		ends[start] = max(ends[start], start+len(value))
		offset = start + 1
	}
}

func skipMatch(ends []int, start int) int {
	end := ends[start]
	for index := start + 1; index < min(end, len(ends)); index++ {
		end = max(end, ends[index])
	}
	return end
}
