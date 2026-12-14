package jobs

import (
	"errors"
	"time"
)

var ErrIDOccupied = errors.New("job ID already reserved")

type LogStore interface {
	Create(id string) (LogFile, error)
	Prune(cutoff time.Time) error
}
