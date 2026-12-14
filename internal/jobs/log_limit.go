package jobs

import (
	"strings"
	"unicode/utf8"
)

type LogLimit struct {
	Lines int
	Chars int
}

func (limit LogLimit) tail(text string) string {
	if limit.Chars > 0 {
		end := len(text)
		for remaining := limit.Chars; remaining > 0 && end > 0; remaining-- {
			_, width := utf8.DecodeLastRuneInString(text[:end])
			end -= width
		}
		return text[end:]
	}

	if limit.Lines <= 0 {
		return text
	}
	// A final newline terminates the last line, without creating another empty line.
	end := len(strings.TrimSuffix(text, "\n"))
	for remaining := limit.Lines; remaining > 0; remaining-- {
		separator := strings.LastIndexByte(text[:end], '\n')
		if separator < 0 {
			return text
		}
		end = separator
	}
	return text[end+1:]
}
