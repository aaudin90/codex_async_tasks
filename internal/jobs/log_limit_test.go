package jobs

import "testing"

func TestTail_LineBoundariesAndUnicode_PreservesText(t *testing.T) {
	lines := LogLimit{Lines: 2}
	if lines.tail("first\r\nrow\r\nlast\r\n") != "row\r\nlast\r\n" {
		t.Fatal("incorrect CRLF tail")
	}
	if lines.tail("first\n\nlast") != "\nlast" {
		t.Fatal("empty line lost")
	}
	if lines.tail("") != "" || lines.tail("one") != "one" {
		t.Fatal("short tail changed")
	}
	chars := LogLimit{Chars: 2}
	if chars.tail("firsté🙂") != "é🙂" {
		t.Fatal("split Unicode code point")
	}
}
