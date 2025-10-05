package mdc1200

import (
	"fmt"
	"math"
)

const (
	twoPi             = 2.0 * math.Pi
	codewordLength    = 14
	bitsyncLength     = 5
	preambleLength    = 7
	defaultPreambles = 2
)

type Encoder struct {
	SampleRate        float64
	Incr              float64
	NumberOfPreambles int
}

func NewEncoder(sampleRate float64) *Encoder {
	return &Encoder{
		SampleRate:        sampleRate,
		Incr:              (1200.0 * twoPi) / sampleRate,
		NumberOfPreambles: defaultPreambles,
	}
}

func (e *Encoder) packData(data []byte) error {
	if len(data) != codewordLength {
		return fmt.Errorf("data for packData must be %d bytes long", codewordLength)
	}

	// 1. Calculate CRC
	ccrc := ComputeCRC(data, 4)
	data[4] = byte(ccrc & 0x00FF)
	data[5] = byte((ccrc >> 8) & 0x00FF)
	data[6] = 0x00

	// 2. Convolutional Encoding - LSB first (j: 0→7)
	var csr [7]int
	for i := 0; i < 7; i++ {
		data[i+7] = 0
		for j := 0; j <= 7; j++ {
			for k := 6; k > 0; k-- {
				csr[k] = csr[k-1]
			}
			csr[0] = (int(data[i]) >> uint(j)) & 0x01
			b := csr[0] + csr[2] + csr[5] + csr[6]
			data[i+7] |= byte((b & 0x01) << uint(j))
		}
	}

	// 3. Bit Interleaving - LSB first (j: 0→7)
	var lbits [112]int
	l, m := 0, 0
	for i := 0; i < 14; i++ {
		for j := 0; j <= 7; j++ {
			lbits[l] = (int(data[i]) >> uint(j)) & 0x01
			l += 16
			if l > 111 {
				m++
				l = m
			}
		}
	}

	// 4. Re-pack - MSB first (j: 7→0)
	l = 0
	for i := 0; i < 14; i++ {
		data[i] = 0
		for j := 7; j >= 0; j-- {
			if lbits[l] != 0 {
				data[i] |= (1 << uint(j))
			}
			l++
		}
	}
	return nil
}

func (e *Encoder) CreateSingle(packet Packet) ([]byte, error) {
	numPreamblesToSend := e.NumberOfPreambles + 1
	dataSize := (numPreamblesToSend * preambleLength) + bitsyncLength + codewordLength
	dataStream := make([]byte, dataSize)
	offset := 0

	preamble := []byte{0x00, 0x00, 0x00, 0xAA, 0xAA, 0xAA, 0xAA}
	for i := 0; i < numPreamblesToSend; i++ {
		copy(dataStream[offset:], preamble)
		offset += preambleLength
	}

	sync := []byte{0x07, 0x09, 0x2A, 0x44, 0x6F}
	copy(dataStream[offset:], sync)
	offset += bitsyncLength

	codeword := make([]byte, codewordLength)
	codeword[0] = packet.Operation
	codeword[1] = packet.Argument
	codeword[2] = byte((packet.UnitID >> 8) & 0xFF)
	codeword[3] = byte(packet.UnitID & 0xFF)

	if err := e.packData(codeword); err != nil {
		return nil, fmt.Errorf("failed to pack codeword: %w", err)
	}

	copy(dataStream[offset:], codeword)
	return dataStream, nil
}

func (e *Encoder) CreateDouble(packet1, packet2 Packet) ([]byte, error) {
	numPreamblesToSend := e.NumberOfPreambles + 1
	dataSize := (numPreamblesToSend * preambleLength) + bitsyncLength + (codewordLength * 2)
	dataStream := make([]byte, dataSize)
	offset := 0

	preamble := []byte{0x00, 0x00, 0x00, 0xAA, 0xAA, 0xAA, 0xAA}
	for i := 0; i < numPreamblesToSend; i++ {
		copy(dataStream[offset:], preamble)
		offset += preambleLength
	}

	sync := []byte{0x07, 0x09, 0x2A, 0x44, 0x6F}
	copy(dataStream[offset:], sync)
	offset += bitsyncLength

	codeword1 := make([]byte, codewordLength)
	codeword1[0] = packet1.Operation
	codeword1[1] = packet1.Argument
	codeword1[2] = byte((packet1.UnitID >> 8) & 0xFF)
	codeword1[3] = byte(packet1.UnitID & 0xFF)

	if err := e.packData(codeword1); err != nil {
		return nil, fmt.Errorf("failed to pack first codeword: %w", err)
	}
	copy(dataStream[offset:], codeword1)
	offset += codewordLength

	codeword2 := make([]byte, codewordLength)
	codeword2[0] = packet2.Operation
	codeword2[1] = packet2.Argument
	codeword2[2] = byte((packet2.UnitID >> 8) & 0xFF)
	codeword2[3] = byte(packet2.UnitID & 0xFF)

	if err := e.packData(codeword2); err != nil {
		return nil, fmt.Errorf("failed to pack second codeword: %w", err)
	}
	copy(dataStream[offset:], codeword2)

	return dataStream, nil
}

func (e *Encoder) GenerateMDC1200Audio(data []byte, sampleRate float64) []float64 {
	samplesPerBit := sampleRate / 1200.0
	totalSamples := int(math.Ceil(float64(len(data)*8) * samplesPerBit))
	audio := make([]float64, totalSamples)

	th := 0.0
	tth := 0.0
	bpos := 0
	ipos := 0
	lb := 0
	xorBit := 1

	for i := 0; i < totalSamples; i++ {
		th += e.Incr
		if th >= twoPi {
			th -= twoPi
			ipos++
			if ipos > 7 {
				ipos = 0
				bpos++
				if bpos >= len(data) {
					audio[i] = 0.0
					continue
				}
			}

			// Read MSB first: bit 7 down to 0
			b := (int(data[bpos]) >> uint(7-ipos)) & 0x01
			if b != lb {
				xorBit = 1
				lb = b
			} else {
				xorBit = 0
			}
		}

		if xorBit != 0 {
			tth += 1.5 * e.Incr
		} else {
			tth += 1.0 * e.Incr
		}

		if tth >= twoPi {
			tth -= twoPi
		}

		audio[i] = math.Sin(tth)
	}

	return audio
}