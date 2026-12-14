package jobs

type Job struct {
	ID       string   `json:"id"`
	Result   Result   `json:"result"`
	Delivery Delivery `json:"delivery"`
}
