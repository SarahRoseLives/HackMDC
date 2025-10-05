package mdc1200

import "fmt"

// Packet holds the core data for a single MDC-1200 codeword.
type Packet struct {
	Operation byte
	Argument  byte
	UnitID    uint16
}

// String provides a human-readable representation of the packet.
func (p Packet) String() string {
	return fmt.Sprintf("Op: 0x%02X, Arg: 0x%02X, ID: 0x%04X", p.Operation, p.Argument, p.UnitID)
}