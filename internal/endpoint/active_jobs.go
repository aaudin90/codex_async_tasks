package endpoint

import "github.com/aaudin90/codex_async_tasks/internal/jobs"

type activeJobs struct {
	Jobs []jobs.JobStatus `json:"jobs"`
}
