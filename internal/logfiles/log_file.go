package logfiles

import (
	"errors"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type logFile struct {
	mutex         sync.Mutex
	store         *Store
	name          string
	owner         *os.File
	closedInfo    os.FileInfo
	failure       error
	stableSize    int64
	pending       []byte
	preview       []byte
	previewOnDisk bool
}

func (file *logFile) Append(stable, preview []byte) error {
	file.mutex.Lock()
	defer file.mutex.Unlock()
	if file.owner == nil {
		return os.ErrClosed
	}
	if file.failure != nil {
		return file.failure
	}
	if err := file.removeWrittenPreview(); err != nil {
		file.failure = err
		return err
	}
	if err := file.appendStable(stable); err != nil {
		file.failure = err
		return err
	}
	file.preview = append(file.preview[:0], preview...)
	return nil
}

func (file *logFile) Tail() (string, bool, error) {
	file.mutex.Lock()
	defer file.mutex.Unlock()
	if file.failure != nil {
		return "", false, file.failure
	}
	if file.owner == nil {
		return file.readClosedTail()
	}
	if err := file.flushRemainder(); err != nil {
		file.failure = err
		return "", false, err
	}
	return readTail(file.owner)
}

func (file *logFile) Close() error {
	file.mutex.Lock()
	defer file.mutex.Unlock()
	if file.owner == nil {
		return file.failure
	}
	if file.failure == nil {
		file.failure = file.flushRemainder()
	}
	info, finishErr := finishLog(file.owner)
	closeErr := file.owner.Close()
	file.closedInfo = info
	file.owner = nil
	file.pending = nil
	file.preview = nil
	file.failure = errors.Join(file.failure, finishErr, closeErr)
	return file.failure
}

func finishLog(file *os.File) (os.FileInfo, error) {
	stamp := unix.NsecToTimeval(time.Now().UnixNano())
	if err := unix.Futimes(int(file.Fd()), []unix.Timeval{stamp, stamp}); err != nil {
		return nil, err
	}
	return file.Stat()
}
