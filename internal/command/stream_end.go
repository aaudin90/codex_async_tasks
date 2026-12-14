package command

type streamEnd uint8

const (
	streamEOF streamEnd = iota
	streamInterrupted
)
