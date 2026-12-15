package jobs

type JobLog interface {
	LogFile
	Save(thread string, job Job) error
}
