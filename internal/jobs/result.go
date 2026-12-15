package jobs

const OutputLimit = 16 * 1024

type Result struct {
	LogError  bool   `json:"logError,omitempty"`
	State     State  `json:"state"`
	ExitCode  int    `json:"exitCode"`
	Output    string `json:"output,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}
