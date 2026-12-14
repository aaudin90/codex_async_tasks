package jobs

type LogFile interface {
	Append(stable, preview []byte) error
	Tail() (string, bool, error)
	Close() error
}
