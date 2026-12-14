package command

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOutput_SecretSplitBetweenWrites_ReplacesPreviewWithPersistentMask(t *testing.T) {
	const secret = "example-split-secret"
	const boundary = 9
	log := &memoryLog{}
	capture := newOutput([]string{"EXAMPLE_TOKEN=" + secret}, log)
	before := "before " + strings.Repeat(" ", 4096-len("before ")-boundary)
	writeOutput(t, capture, before+secret[:boundary])
	if log.stable.String() != before || log.preview != redactionMask {
		t.Fatal("log committed an unfinished secret prefix")
	}
	writeOutput(t, capture, secret[boundary:]+" after")
	finishOutput(t, capture)
	if log.stable.String() != before+"[REDACTED] after" || log.preview != "" {
		t.Fatal("log did not replace preview with a persistent mask")
	}
}

func TestOutput_OverlappingSecretsAcrossWrites_EmitsSingleMask(t *testing.T) {
	const first = "alpha-bravo"
	const second = "bravo-charlie"
	const third = "charlie-delta"
	log := &memoryLog{}
	capture := newOutput([]string{"A_TOKEN=" + first, "B_TOKEN=" + second, "C_TOKEN=" + third}, log)
	parts := []string{"before " + first, second[5:], third[7:] + " after"}
	snapshots := []string{"before [REDACTED]", "before [REDACTED]", "before [REDACTED] after"}
	for index, part := range parts {
		writeOutput(t, capture, part)
		if text, _, err := log.Tail(); err != nil || text != snapshots[index] {
			t.Fatal("live log exposed part of an overlapping secret")
		}
	}
	finishOutput(t, capture)
	if log.stable.String() != "before [REDACTED] after" || log.preview != "" {
		t.Fatal("log did not merge overlapping redactions")
	}
}

func TestOutput_CleanEndWithPartialPrefix_ReleasesNonmatchingBytesOnly(t *testing.T) {
	log := &memoryLog{}
	capture := newOutput([]string{"A_TOKEN=abcDEFghi", "B_TOKEN=DEF"}, log)
	writeOutput(t, capture, "abcDEFgh")
	if log.stable.String() != "" || log.preview != redactionMask {
		t.Fatal("live log revealed an unfinished secret")
	}
	finishOutput(t, capture)
	if log.stable.String() != "abc[REDACTED]gh" || log.preview != "" {
		t.Fatal("clean EOF lost output or the mask within the pending prefix")
	}
}

func TestOutput_InvalidUTF8AtHeadCutoff_ReturnsBoundedValidResult(t *testing.T) {
	capture := newOutput(nil, &memoryLog{})
	writeOutput(t, capture, "\xff"+strings.Repeat("界", outputLimit/3+1))
	finishOutput(t, capture)
	text, truncated := capture.sanitized(streamEOF)
	if !truncated || len(text) > outputLimit || !utf8.ValidString(text) || !strings.HasPrefix(text, "�") {
		t.Fatal("invalid encoding or size of result output")
	}
}

func writeOutput(t *testing.T, capture *output, part string) {
	t.Helper()
	if written, err := capture.Write([]byte(part)); err != nil || written != len(part) {
		t.Fatal("could not write output")
	}
}

func finishOutput(t *testing.T, capture *output) {
	t.Helper()
	if err := capture.finish(streamEOF); err != nil {
		t.Fatal("could not finalize output")
	}
}
