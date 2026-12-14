package endpoint

import (
	"errors"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

type jobLogsInput struct {
	JobID string `json:"job_id" jsonschema:"ID returned by start_job in this thread."`
	Lines *int   `json:"lines,omitempty" jsonschema:"Last N lines. Positive, defaults to 50 when chars is absent."`
	Chars *int   `json:"chars,omitempty" jsonschema:"Last N Unicode code points. Positive, mutually exclusive with lines."`
}

func (input jobLogsInput) logLimit() (jobs.LogLimit, error) {
	switch {
	case input.Lines != nil && input.Chars != nil:
		return jobs.LogLimit{}, errors.New("choose lines or chars, not both")
	case input.Lines != nil:
		if *input.Lines < 1 {
			return jobs.LogLimit{}, errors.New("lines must be positive")
		}
		return jobs.LogLimit{Lines: *input.Lines}, nil
	case input.Chars != nil:
		if *input.Chars < 1 {
			return jobs.LogLimit{}, errors.New("chars must be positive")
		}
		return jobs.LogLimit{Chars: *input.Chars}, nil
	default:
		return jobs.LogLimit{Lines: 50}, nil
	}
}
