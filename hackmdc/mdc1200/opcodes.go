package mdc1200

// Op-code constants for MDC-1200 packets
const (
	// Single Packets
	OpEmergency      = 0x00
	OpPttId          = 0x01
	OpRadioCheckAck  = 0x03
	OpStatusResponse = 0x06
	OpMessage        = 0x07
	OpRadioInhibitAck= 0x0B
	OpRemoteMonitor  = 0x11
	OpEmergencyAck   = 0x20
	OpStatusRequest  = 0x22
	OpRttAck         = 0x23 // Also Message Ack
	OpRadioInhibit   = 0x2B
	OpRac            = 0x30
	OpRtt1           = 0x40
	OpRadioCheck     = 0x63

	// Double Packets
	OpDoublePacketType1  = 0x35
	OpDoublePacketType2  = 0x55
	OpSelectiveCall1     = 0x80
	OpCallAlertNoAck     = 0x81
	OpSelectiveCall2     = 0x82
	OpCallAlertAckExpected = 0x83
	OpCallAlertAck       = 0xA0
)

// Argument constants for MDC-1200 packets
const (
	ArgNoArg         = 0x00
	ArgRtt           = 0x01
	ArgStatusReq     = 0x06
	ArgCancelInhibit = 0x0C
	ArgCallAlert     = 0x0D
	ArgPttPre        = 0x80
	ArgRadioCheck    = 0x85
	ArgDoublePacketTo= 0x89 // Target ID in double packet
	ArgRemoteMonitor = 0x8A
)