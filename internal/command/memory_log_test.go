package command

import (
	"errors"
	"strings"
	"sync"
)

type memoryLog struct {
	mutex       sync.Mutex
	stable      strings.Builder
	preview     string
	appendCount int
	failAt      int
	closed      bool
}

func (l *memoryLog) Append(stable, preview []byte) error {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.appendCount++
	if l.appendCount == l.failAt {
		return errors.ErrUnsupported
	}
	_, _ = l.stable.Write(stable)
	l.preview = string(preview)
	return nil
}

func (l *memoryLog) Tail() (string, bool, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.stable.String() + l.preview, false, nil
}

func (l *memoryLog) Close() error {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.closed = true
	return nil
}
