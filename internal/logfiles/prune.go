package logfiles

import (
	"errors"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func (store *Store) Prune(cutoff time.Time) error {
	directory, err := store.openDirectory()
	if err != nil {
		return err
	}
	defer func() { _ = directory.Close() }()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return err
	}
	var pruneErr error
	for _, entry := range entries {
		if err := pruneEntry(directory, entry, cutoff); err != nil {
			pruneErr = errors.Join(pruneErr, err)
		}
	}
	return pruneErr
}

func pruneEntry(directory *os.File, entry os.DirEntry, cutoff time.Time) error {
	id, isLog := strings.CutSuffix(entry.Name(), ".log")
	if !isLog || !entry.Type().IsRegular() || !jobIDPattern.MatchString(id) {
		return nil
	}
	info, err := entry.Info()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
		return nil
	}
	return pruneLog(directory, entry.Name(), cutoff)
}

func pruneLog(directory *os.File, name string, cutoff time.Time) error {
	file, err := openFile(directory, name, unix.O_RDONLY|unix.O_NONBLOCK)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ELOOP) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil
		}
		return err
	}
	return removeExpiredLog(directory, file, cutoff)
}

func removeExpiredLog(directory, file *os.File, cutoff time.Time) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
		return nil
	}
	if err := verifyLogPath(directory, file); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return unix.Unlinkat(int(directory.Fd()), file.Name(), 0)
}
