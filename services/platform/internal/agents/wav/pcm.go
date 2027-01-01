// Package wav validates the canonical mono PCM16 format used by the cabinet.
package wav

import "encoding/binary"

func Valid(b []byte) bool {
	le := binary.LittleEndian
	return len(b) > 44 && len(b)%2 == 0 && string(b[:4]) == "RIFF" && string(b[8:16]) == "WAVEfmt " &&
		string(b[36:40]) == "data" && le.Uint32(b[4:]) == uint32(len(b)-8) && le.Uint32(b[16:]) == 16 &&
		le.Uint16(b[20:]) == 1 && le.Uint16(b[22:]) == 1 && le.Uint32(b[24:]) > 0 && le.Uint16(b[32:]) == 2 &&
		le.Uint16(b[34:]) == 16 && le.Uint32(b[40:]) == uint32(len(b)-44)
}
