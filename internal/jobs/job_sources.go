package jobs

import "time"

type JobSources struct {
	Logs   LogStore
	Now    func() time.Time
	DrawID func() uint32
}
