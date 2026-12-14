package logfiles

import (
	"bytes"
	"errors"
	"os"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const tailSize = 64 * 1024

func (file *logFile) readClosedTail() (string, bool, error) {
	directory, err := file.store.openDirectory()
	if err != nil {
		return "", false, err
	}
	defer func() { _ = directory.Close() }()
	reader, err := openFile(directory, file.name, unix.O_RDONLY|unix.O_NONBLOCK)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = reader.Close() }()
	if err := lockClosedLog(directory, reader, file.closedInfo); err != nil {
		return "", false, err
	}
	return readTail(reader)
}

func lockClosedLog(directory, reader *os.File, expected os.FileInfo) error {
	if err := unix.Flock(int(reader.Fd()), unix.LOCK_SH|unix.LOCK_NB); err != nil {
		return err
	}
	info, err := reader.Stat()
	if err != nil {
		return err
	}
	if info.Mode() != 0o600 || !os.SameFile(expected, info) || info.Size() != expected.Size() ||
		!info.ModTime().Equal(expected.ModTime()) {
		return errors.New("log file changed")
	}
	return verifyLogPath(directory, reader)
}

func readTail(file *os.File) (string, bool, error) {
	info, err := file.Stat()
	if err != nil {
		return "", false, err
	}
	start := max(0, info.Size()-tailSize)
	buffer := make([]byte, info.Size()-start)
	if _, err := file.ReadAt(buffer, start); err != nil {
		return "", false, err
	}
	if start > 0 {
		buffer = skipPartialRune(buffer)
	}
	buffer = bytes.ToValidUTF8(buffer, []byte("�"))
	if len(buffer) > tailSize {
		return string(skipPartialRune(buffer[len(buffer)-tailSize:])), true, nil
	}
	return string(buffer), start > 0, nil
}

func skipPartialRune(buffer []byte) []byte {
	for len(buffer) > 0 && !utf8.RuneStart(buffer[0]) {
		buffer = buffer[1:]
	}
	return buffer
}
