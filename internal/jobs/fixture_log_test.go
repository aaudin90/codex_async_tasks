package jobs

import "time"

type fixtureLog struct {
	occupied string
	onCreate func()
}

func (f fixtureLog) Create(id string) (LogFile, error) {
	if f.onCreate != nil {
		f.onCreate()
	}
	if id == f.occupied {
		return nil, ErrIDOccupied
	}
	return f, nil
}

func (fixtureLog) Prune(time.Time) error       { return nil }
func (fixtureLog) Append([]byte, []byte) error { return nil }
func (fixtureLog) Tail() (string, bool, error) { return "first\nlast\n", false, nil }
func (fixtureLog) Close() error                { return nil }
