package logfiles

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/sys/unix"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

var jobIDPattern = regexp.MustCompile(`^[0-9a-f]{8}$`)

type Store struct {
	path     string
	identity os.FileInfo
}

func Open(directory string) (*Store, error) {
	if !filepath.IsAbs(directory) {
		return nil, errors.New("log directory must be absolute")
	}
	directory = filepath.Clean(directory)
	if err := os.Mkdir(directory, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	file, err := openDirectory(directory)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	identity, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if identity.Mode() != os.ModeDir|0o700 {
		return nil, errors.New("log directory must have mode 0700")
	}
	return &Store{path: directory, identity: identity}, nil
}

func (store *Store) Create(id string) (jobs.LogFile, error) {
	if !jobIDPattern.MatchString(id) {
		return nil, errors.New("invalid job ID")
	}
	directory, err := store.openDirectory()
	if err != nil {
		return nil, err
	}
	defer func() { _ = directory.Close() }()
	name := id + ".log"
	file, err := openFile(directory, name, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL)
	if errors.Is(err, os.ErrExist) {
		return nil, jobs.ErrIDOccupied
	}
	if err != nil {
		return nil, err
	}
	if err := lockNewLog(directory, file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return &logFile{store: store, name: name, owner: file}, nil
}

func (store *Store) openDirectory() (*os.File, error) {
	directory, err := openDirectory(store.path)
	if err != nil {
		return nil, err
	}
	info, err := directory.Stat()
	if err != nil {
		_ = directory.Close()
		return nil, err
	}
	if !os.SameFile(store.identity, info) || info.Mode() != os.ModeDir|0o700 {
		_ = directory.Close()
		return nil, errors.New("log directory changed")
	}
	return directory, nil
}
