package jobs

type State string

const (
	Running   State = "running"
	Canceling State = "canceling"
	Canceled  State = "canceled"
	Finished  State = "finished"
	Failed    State = "failed"
	TimedOut  State = "timed_out"
)
