package entropy

import (
	"crypto/rand"
	"encoding/binary"
)

func DrawJobID() uint32 {
	var bytes [4]byte
	rand.Read(bytes[:])
	return binary.BigEndian.Uint32(bytes[:])
}
