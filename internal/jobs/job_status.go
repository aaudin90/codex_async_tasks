package jobs

type JobStatus struct {
	JobID string `json:"job_id"`
	State State  `json:"state"`
}
