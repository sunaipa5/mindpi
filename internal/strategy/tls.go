package strategy

import "encoding/binary"

// findSNIRange returns the [start, end) byte bounds of the first TLS SNI hostname.
func findSNIRange(data []byte) (int, int, bool) {
	if len(data) < 9 || data[0] != 0x16 || data[1] != 0x03 {
		return 0, 0, false
	}
	recLen := int(binary.BigEndian.Uint16(data[3:5]))
	recEnd := 5 + recLen
	if recEnd < 9 || recEnd > len(data) {
		return 0, 0, false
	}
	if data[5] != 0x01 {
		return 0, 0, false
	}

	hsLen := int(data[6])<<16 | int(data[7])<<8 | int(data[8])
	pos := 9
	hsEnd := pos + hsLen
	if hsEnd > recEnd {
		return 0, 0, false
	}

	// Skip legacy_version (2) and random (32).
	if pos+34 > hsEnd {
		return 0, 0, false
	}
	pos += 34

	if pos+1 > hsEnd {
		return 0, 0, false
	}
	pos += 1 + int(data[pos]) // session_id

	if pos+2 > hsEnd {
		return 0, 0, false
	}
	pos += 2 + int(binary.BigEndian.Uint16(data[pos:pos+2])) // cipher_suites

	if pos+1 > hsEnd {
		return 0, 0, false
	}
	pos += 1 + int(data[pos]) // compression_methods

	if pos+2 > hsEnd {
		return 0, 0, false
	}
	extTotal := int(binary.BigEndian.Uint16(data[pos : pos+2]))
	pos += 2
	extEnd := pos + extTotal
	if extEnd > hsEnd {
		return 0, 0, false
	}

	for pos+4 <= extEnd {
		extType := binary.BigEndian.Uint16(data[pos : pos+2])
		extLen := int(binary.BigEndian.Uint16(data[pos+2 : pos+4]))
		pos += 4
		if pos+extLen > extEnd {
			return 0, 0, false
		}
		if extType == 0x0000 {
			if extLen < 2 {
				return 0, 0, false
			}
			listLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
			lp := pos + 2
			listEnd := lp + listLen
			if listEnd > pos+extLen {
				return 0, 0, false
			}
			for lp+3 <= listEnd {
				nameType := data[lp]
				nameLen := int(binary.BigEndian.Uint16(data[lp+1 : lp+3]))
				start := lp + 3
				end := start + nameLen
				if end > listEnd {
					return 0, 0, false
				}
				if nameType == 0x00 && nameLen > 0 {
					return start, end, true
				}
				lp = end
			}
			return 0, 0, false
		}
		pos += extLen
	}

	return 0, 0, false
}
