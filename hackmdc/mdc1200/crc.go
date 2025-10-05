package mdc1200

// flip reverses the bits of a number.
func flip(in uint16, bitnum int) uint16 {
	var out uint16 = 0
	var j uint16 = 1
	var i uint16
	for i = 1 << (bitnum - 1); i != 0; i >>= 1 {
		if (in & i) != 0 {
			out |= j
		}
		j <<= 1
	}
	return out
}

// ComputeCRC calculates the CRC for a given byte slice.
func ComputeCRC(p []byte, length int) uint16 {
	var crc uint16 = 0x0000
	var bit uint16

	for i := 0; i < length; i++ {
		c := uint16(p[i])
		c = flip(c, 8)

		for j := 0x80; j != 0; j >>= 1 {
			bit = crc & 0x8000
			crc <<= 1
			if (c & uint16(j)) != 0 {
				bit ^= 0x8000
			}
			if bit != 0 {
				crc ^= 0x1021
			}
		}
	}

	crc = flip(crc, 16)
	crc ^= 0xFFFF
	crc &= 0xFFFF

	return crc
}