package command

import "strings"

type streamRedactor struct {
	values  []string
	pending string
	covered int
}

func (r *streamRedactor) consume(part []byte) (string, string) {
	raw := r.pending + string(part)
	boundary := len(raw) - longestSecretPrefix(raw, r.values)
	stable, covered := r.render(raw, boundary)
	// Only a possible secret suffix can change when the next bytes arrive.
	r.pending = strings.Clone(raw[boundary:])
	r.covered = covered
	return stable, r.preview()
}

func (r *streamRedactor) finish(end streamEnd) string {
	if end == streamInterrupted {
		return r.preview()
	}
	stable, _ := r.render(r.pending, len(r.pending))
	return stable
}

func (r *streamRedactor) render(raw string, boundary int) (string, int) {
	ends := secretMatches(raw, r.values, len(raw))
	if r.covered > 0 {
		// Extend the redaction already emitted if its covered bytes overlap another match.
		ends[0] = max(ends[0], r.covered)
	}
	return renderRedactions(raw, ends, boundary, r.covered)
}

func (r *streamRedactor) preview() string {
	if len(r.pending) > 0 && r.covered == 0 {
		return redactionMask
	}
	return ""
}
