package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"hackmdc/mdc1200"

	"github.com/samuel/go-hackrf/hackrf"
)

// lowPassFilter smooths the sharp edges of the raw MSK audio signal.
// This makes the final RF signal much cleaner and easier for a receiver to decode.
func lowPassFilter(input []float64, sampleRate float64, cutoffFreq float64) []float64 {
	output := make([]float64, len(input))
	rc := 1.0 / (2.0 * math.Pi * cutoffFreq)
	alpha := (1.0 / sampleRate) / (rc + (1.0 / sampleRate))

	if len(input) > 0 {
		output[0] = input[0]
		for i := 1; i < len(input); i++ {
			output[i] = output[i-1] + alpha*(input[i]-output[i-1])
		}
	}
	return output
}


// modulateFM takes an audio signal and converts it into I/Q samples for FM transmission.
func modulateFM(audio []float64, sampleRate, freqDev, carrierOffset float64) []byte {
    samples := make([]byte, len(audio)*2)
    phase := 0.0

    for i, audioSample := range audio {
       instantaneousFreq := carrierOffset + (freqDev * audioSample)
       phaseIncrement := 2.0 * math.Pi * instantaneousFreq / sampleRate
       phase += phaseIncrement
       for phase >= 2.0*math.Pi {
          phase -= 2.0 * math.Pi
       }
       for phase < 0 {
          phase += 2.0 * math.Pi
       }
       // Convert phase to I/Q samples (8-bit signed)
       iSample := int8(127.0 * math.Cos(phase))
       qSample := int8(127.0 * math.Sin(phase))
       samples[i*2] = byte(iSample)
       samples[i*2+1] = byte(qSample)
    }
    return samples
}

func main() {
    // --- Command-line flags ---
    // HackRF parameters
    freq := flag.Float64("freq", 145.1, "Transmit frequency in MHz")
    sampleRate := flag.Float64("samplerate", 2.0, "Sample rate in MS/s")
    gain := flag.Int("gain", 30, "TX VGA gain (0-47)")
    amp := flag.Bool("amp", false, "Enable TX RF amplifier")
    freqDev := flag.Float64("dev", 2500, "FM frequency deviation in Hz")

    // MDC-1200 parameters
    msgTypeHelp := "MDC message type to send. Required. \nOptions: ptt, stun, unstun, check, page, selcall, status, msg, emergack"
    msgType := flag.String("type", "", msgTypeHelp)
    myID := flag.Int("myid", 0x1234, "Source MDC ID (hex)")
    targetID := flag.Int("targetid", 0x4321, "Target MDC ID (hex)")
    arg := flag.Int("arg", 0x00, "Argument for message types that require one (e.g., status, message)")

    flag.Parse()

    if *msgType == "" {
       fmt.Println("Error: -type flag is required. See usage below:")
       flag.PrintDefaults()
       os.Exit(1)
    }

    log.Println("--- MDC-1200 HackRF Transmitter ---")
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    rfSampleRate := *sampleRate * 1e6

    // --- MDC-1200 Packet Generation ---
    encoder := mdc1200.NewEncoder(rfSampleRate)
    var mdcData []byte
    var err error

    log.Printf("Mode: MDC-1200 %s", strings.ToUpper(*msgType))

    myPacketID := uint16(*myID)
    targetPacketID := uint16(*targetID)
    argument := byte(*arg)

    switch strings.ToLower(*msgType) {
    case "ptt":
       pckt := mdc1200.Packet{
          Operation: mdc1200.OpPttId,
          Argument:  mdc1200.ArgPttPre, // Using Pre-PTT ID
          UnitID:    myPacketID,
       }
       mdcData, err = encoder.CreateSingle(pckt)
    case "stun":
       pckt := mdc1200.Packet{
          Operation: mdc1200.OpRadioInhibit,
          Argument:  mdc1200.ArgNoArg,
          UnitID:    targetPacketID,
       }
       mdcData, err = encoder.CreateSingle(pckt)
    case "unstun", "revive":
       pckt := mdc1200.Packet{
          Operation: mdc1200.OpRadioInhibit,
          Argument:  mdc1200.ArgCancelInhibit,
          UnitID:    targetPacketID,
       }
       mdcData, err = encoder.CreateSingle(pckt)
    case "check":
       pckt := mdc1200.Packet{
          Operation: mdc1200.OpRadioCheck,
          Argument:  mdc1200.ArgRadioCheck,
          UnitID:    targetPacketID,
       }
       mdcData, err = encoder.CreateSingle(pckt)
    case "page", "alert":
       pckt1 := mdc1200.Packet{
          Operation: mdc1200.OpDoublePacketType1,
          Argument:  mdc1200.ArgDoublePacketTo,
          UnitID:    targetPacketID,
       }
       pckt2 := mdc1200.Packet{
          Operation: mdc1200.OpCallAlertAckExpected,
          Argument:  mdc1200.ArgCallAlert,
          UnitID:    myPacketID,
       }
       mdcData, err = encoder.CreateDouble(pckt1, pckt2)
    case "selcall":
       pckt1 := mdc1200.Packet{
          Operation: mdc1200.OpDoublePacketType1,
          Argument:  mdc1200.ArgDoublePacketTo,
          UnitID:    targetPacketID,
       }
       pckt2 := mdc1200.Packet{
          Operation: mdc1200.OpSelectiveCall1,
          Argument:  mdc1200.ArgCallAlert,
          UnitID:    myPacketID,
       }
       mdcData, err = encoder.CreateDouble(pckt1, pckt2)
    case "status":
       pckt := mdc1200.Packet{
          Operation: mdc1200.OpStatusRequest,
          Argument:  mdc1200.ArgStatusReq,
          UnitID:    targetPacketID,
       }
       mdcData, err = encoder.CreateSingle(pckt)
    case "msg", "message":
       pckt := mdc1200.Packet{
          Operation: mdc1200.OpMessage,
          Argument:  argument,
          UnitID:    targetPacketID,
       }
       mdcData, err = encoder.CreateSingle(pckt)
    case "emergack":
       pckt := mdc1200.Packet{
          Operation: mdc1200.OpEmergencyAck,
          Argument:  mdc1200.ArgNoArg,
          UnitID:    targetPacketID,
       }
       mdcData, err = encoder.CreateSingle(pckt)
    default:
       log.Fatalf("Unknown message type: %s", *msgType)
    }

    if err != nil {
       log.Fatalf("Failed to create MDC packet: %v", err)
    }

    // Generate the MSK audio waveform from the binary data
    log.Println("Generating MSK audio waveform...")
    audioSignal := encoder.GenerateMDC1200Audio(mdcData, rfSampleRate)
    log.Printf("Generated %d audio samples.", len(audioSignal))

    // **APPLY LOW-PASS FILTER FOR A CLEANER SIGNAL**
	log.Println("Applying low-pass filter to audio signal...")
	filteredAudio := lowPassFilter(audioSignal, rfSampleRate, 2400.0) // Cutoff at 2.4 kHz

    // Modulate the audio signal into FM I/Q samples
    log.Println("Performing FM modulation...")
    fmSamples := modulateFM(filteredAudio, rfSampleRate, *freqDev, 0) // carrierOffset is 0 for baseband
    log.Printf("Generated %d I/Q sample pairs.", len(fmSamples)/2)

    // --- HackRF Initialization and Configuration ---
    if err := hackrf.Init(); err != nil {
       log.Fatalf("hackrf.Init() failed: %v", err)
    }
    defer hackrf.Exit()

    dev, err := hackrf.Open()
    if err != nil {
       log.Fatalf("hackrf.Open() failed: %v", err)
    }
    defer dev.Close()

    if err := dev.SetFreq(uint64(*freq * 1e6)); err != nil {
       log.Fatalf("SetFreq failed: %v", err)
    }
    if err := dev.SetSampleRate(rfSampleRate); err != nil {
       log.Fatalf("SetSampleRate failed: %v", err)
    }
    if err := dev.SetTXVGAGain(*gain); err != nil {
       log.Fatalf("SetTXVGAGain failed: %v", err)
    }
    if err := dev.SetAmpEnable(*amp); err != nil {
       log.Fatalf("SetAmpEnable failed: %v", err)
    }

    log.Printf("Transmitter configured: %.4f MHz, %.1f MS/s, %d dB gain", *freq, *sampleRate, *gain)
    log.Println("Starting transmission burst...")
    log.Println("Press Ctrl+C to stop.")

    txChan := make(chan []byte, 100)

    // Goroutine to handle the TX stream
    go func() {
       err := dev.StartTX(func(buf []byte) error {
          select {
          case samplesChunk, ok := <-txChan:
             if !ok {
                return io.EOF // Channel closed, end stream
             }
             copy(buf, samplesChunk)
             return nil
          case <-ctx.Done():
             return io.EOF // Context cancelled, end stream
          }
       })
       if err != nil && err != hackrf.ErrStreamingExitCalled {
          log.Printf("StartTX failed: %v", err)
       }
    }()

    // Goroutine to feed the I/Q samples into the TX channel
    go func() {
       defer close(txChan)
       const chunkSize = 262144 // Standard HackRF buffer size
       for i := 0; i < len(fmSamples); i += chunkSize {
          end := i + chunkSize
          if end > len(fmSamples) {
             end = len(fmSamples)
          }
          chunk := fmSamples[i:end]
          select {
          case txChan <- chunk:
             // Chunk sent successfully
          case <-ctx.Done():
             log.Println("Transmission cancelled.")
             return
          }
       }
       log.Println("Transmission burst complete.")
    }()

    // --- Wait for interrupt signal ---
    c := make(chan os.Signal, 1)
    signal.Notify(c, os.Interrupt, syscall.SIGTERM)
    <-c

    log.Println("\nReceived interrupt, shutting down...")
    cancel()   // Signal goroutines to stop
    dev.StopTX() // Stop the transmission
    time.Sleep(200 * time.Millisecond) // Allow time for hardware to settle
    log.Println("Shutdown complete.")
}