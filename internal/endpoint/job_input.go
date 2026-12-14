package endpoint

type jobInput struct {
	JobID string `json:"job_id" jsonschema:"ID returned by start_job in this thread."`
}
