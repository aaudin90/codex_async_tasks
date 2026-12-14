package command

import "strings"

func markSecretPrefixes(raw string, values []string, ends []int) {
	length := longestSecretPrefix(raw, values)
	if length != 0 && len(raw)-length < len(ends) {
		ends[len(raw)-length] = len(raw)
	}
}

func longestSecretPrefix(raw string, values []string) int {
	length := 0
	for _, value := range values {
		length = max(length, trailingPrefixLength(raw, value))
	}
	return length
}

func trailingPrefixLength(raw, value string) int {
	start := max(0, len(raw)-len(value)+1)
	first := strings.IndexByte(raw[start:], value[0])
	if first < 0 {
		return 0
	}
	// Failure links keep the search linear even for repeated bytes in a long value.
	trailing := raw[start+first:]
	links := prefixLinks(value[:len(trailing)])
	matched := 0
	for index := range len(trailing) {
		matched = advancePrefix(trailing[index], value, links, matched)
	}
	return matched
}

func prefixLinks(value string) []int {
	links := make([]int, len(value))
	for index := 1; index < len(value); index++ {
		links[index] = advancePrefix(value[index], value, links, links[index-1])
	}
	return links
}

func advancePrefix(next byte, value string, links []int, matched int) int {
	for matched > 0 && next != value[matched] {
		matched = links[matched-1]
	}
	if next == value[matched] {
		matched++
	}
	return matched
}
