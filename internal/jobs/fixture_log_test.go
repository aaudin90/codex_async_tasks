package jobs

import (
	"os"
	"time"
)

type fixtureLog struct {
	occupied string
	onCreate func()
}

func (f fixtureLog) Create(id string) (JobLog, error) {
	if f.onCreate != nil {
		f.onCreate()
	}
	if id == f.occupied {
		return nil, ErrIDOccupied
	}
	return f, nil
}

func (fixtureLog) Save(string, Job) error                       { return nil }
func (fixtureLog) Restore(string, string) (Job, LogFile, error) { return Job{}, nil, os.ErrNotExist }
func (fixtureLog) Prune(time.Time) error                        { return nil }
func (fixtureLog) Append([]byte, []byte) error                  { return nil }
func (fixtureLog) Tail() (string, bool, error)                  { return "first\nlast\n", false, nil }
func (fixtureLog) Close() error                                 { return nil }
