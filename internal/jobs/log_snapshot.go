package jobs

type LogSnapshot struct {
	JobID     string `json:"job_id"`
	State     State  `json:"state"`
	Output    string `json:"output"`
	Truncated bool   `json:"truncated"`
}
