package dns

import (
	"crypto/rand"
	"encoding/binary"
)

func newQueryID() uint16 {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return binary.BigEndian.Uint16(b[:])
}
