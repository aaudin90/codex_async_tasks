package command

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

const outputLimit = jobs.OutputLimit

var errLogWrite = errors.New("failed to write command log")

type output struct {
	buffer      bytes.Buffer
	redactor    streamRedactor
	log         jobs.LogFile
	capacity    int
	truncated   bool
	logError    bool
	interrupted bool
}

func newOutput(environment []string, log jobs.LogFile) *output {
	values := sensitiveValues(environment)
	// Look ahead beyond the limit to catch secrets split at the cutoff.
	capacity := outputLimit
	for _, value := range values {
		capacity = max(capacity, outputLimit+len(value)-1)
	}
	return &output{redactor: streamRedactor{values: values}, log: log, capacity: capacity}
}

// os/exec can return the shell exit code instead of the copy error when WaitDelay closes a pipe.
func (o *output) ReadFrom(source io.Reader) (int64, error) {
	written, err := io.Copy(struct{ io.Writer }{o}, source)
	o.interrupted = err != nil
	return written, err
}

func (o *output) Write(part []byte) (int, error) {
	o.captureStart(part)
	stable, preview := o.redactor.consume(part)
	if err := o.appendLog(stable, preview); err != nil {
		return 0, err
	}
	return len(part), nil
}

func (o *output) captureStart(part []byte) {
	size := min(len(part), o.capacity-o.buffer.Len())
	o.truncated = o.truncated || o.buffer.Len()+len(part) > outputLimit
	_, _ = o.buffer.Write(part[:size])
}

func (o *output) appendLog(stable, preview string) error {
	if o.logError || o.log.Append([]byte(stable), []byte(preview)) != nil {
		o.logError = true
		return errLogWrite
	}
	return nil
}

func (o *output) finish(end streamEnd) error {
	return o.appendLog(o.redactor.finish(end), "")
}

func (o *output) sanitized(end streamEnd) (string, bool) {
	raw := o.buffer.String()
	ends := secretMatches(raw, o.redactor.values, min(len(raw), outputLimit))
	if end == streamInterrupted {
		markSecretPrefixes(raw, o.redactor.values, ends)
	}
	masked, _ := renderRedactions(raw, ends, len(ends), 0)
	text := strings.ToValidUTF8(masked, "�")
	if len(text) <= outputLimit {
		return text, o.truncated
	}
	text = text[:outputLimit]
	for !utf8.ValidString(text) {
		text = text[:len(text)-1]
	}
	return strings.Clone(text), true
}
