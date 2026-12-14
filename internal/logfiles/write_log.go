package logfiles

const blockSize = 4096

func (file *logFile) removeWrittenPreview() error {
	if !file.previewOnDisk {
		return nil
	}
	if err := file.owner.Truncate(file.stableSize); err != nil {
		return err
	}
	file.previewOnDisk = false
	return nil
}

func (file *logFile) appendStable(stable []byte) error {
	for len(stable) > 0 {
		count := min(blockSize-len(file.pending), len(stable))
		file.pending = append(file.pending, stable[:count]...)
		stable = stable[count:]
		if len(file.pending) == blockSize {
			if err := file.flushStable(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (file *logFile) flushStable() error {
	if len(file.pending) == 0 {
		return nil
	}
	if _, err := file.owner.WriteAt(file.pending, file.stableSize); err != nil {
		return err
	}
	file.stableSize += int64(len(file.pending))
	file.pending = file.pending[:0]
	return nil
}

func (file *logFile) flushRemainder() error {
	if err := file.flushStable(); err != nil {
		return err
	}
	if file.previewOnDisk || len(file.preview) == 0 {
		return nil
	}
	if _, err := file.owner.WriteAt(file.preview, file.stableSize); err != nil {
		return err
	}
	file.previewOnDisk = true
	return nil
}
