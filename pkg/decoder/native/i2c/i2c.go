package i2c

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// Decoder implements a native I2C decoder.
type Decoder struct{}

// New returns a new I2C Decoder instance.
func New() *Decoder {
	return &Decoder{}
}

// ID returns the unique identifier for this decoder.
func (d *Decoder) ID() string {
	return "i2c"
}

// Describe returns metadata about this decoder.
func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "i2c",
		Name:        "I2C",
		Description: "Inter-Integrated Circuit (I2C) decoder",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "scl", Description: "Serial Clock Line"},
			{Name: "sda", Description: "Serial Data Line"},
		},
		Options: []decoder.DecoderOption{
			{
				ID:          "address_bits",
				Name:        "Address Bits",
				Description: "I2C address width: 7-bit or 10-bit addressing",
				Type:        "enum",
				Default:     "7",
				EnumValues:  []string{"7", "10"},
			},
		},
		Tier: decoder.TierNative,
	}
}

// i2cEvent represents a decoded I2C bus event.
type i2cEvent int

const (
	evNone    i2cEvent = iota
	evStart            // SDA falls while SCL high
	evStop             // SDA rises while SCL high
	evSCLRise          // SCL rising edge
)

// i2cState is the decoder state machine state.
type i2cState int

const (
	stateIdle    i2cState = iota
	stateAddress          // collecting address bits
	stateData             // collecting data bytes
)

// transaction holds data for an in-progress I2C transaction.
type transaction struct {
	startNs   uint64
	address   uint8
	isRead    bool
	dataBytes []uint8
	ackBits   []bool // ACK (false=ACK, true=NACK) per byte
	bitCount  int
	accumBits uint16
}

// Decode decodes I2C frames from the sample buffer.
func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	if buf == nil {
		return nil, fmt.Errorf("nil sample buffer")
	}

	sclCh, ok := opts.Channels["scl"]
	if !ok {
		return nil, fmt.Errorf("required channel 'scl' not specified")
	}
	sdaCh, ok := opts.Channels["sda"]
	if !ok {
		return nil, fmt.Errorf("required channel 'sda' not specified")
	}

	result := &decoder.DecodeResult{}
	frameIndex := 0

	var tx *transaction
	state := stateIdle

	// Helper: emit a completed transaction as a frame.
	emitFrame := func(endNs uint64) {
		if tx == nil {
			return
		}
		txType := "write"
		if tx.isRead {
			txType = "read"
		}
		var dataHex []string
		for _, b := range tx.dataBytes {
			dataHex = append(dataHex, fmt.Sprintf("0x%02X", b))
		}
		if dataHex == nil {
			dataHex = []string{}
		}
		annotation := fmt.Sprintf("%s @ 0x%02X", txType, tx.address)
		frame := schema.Frame{
			Index:      frameIndex,
			StartNs:    tx.startNs,
			EndNs:      endNs,
			Data: map[string]any{
				"type":    txType,
				"address": fmt.Sprintf("0x%02X", tx.address),
				"data":    dataHex,
			},
			Annotation: annotation,
		}
		result.Frames = append(result.Frames, frame)
		frameIndex++
		tx = nil
		state = stateIdle
	}

	prevSCL := buf.Sample(sclCh, 0)
	prevSDA := buf.Sample(sdaCh, 0)

	for i := uint64(1); i < buf.NumSamples; i++ {
		curSCL := buf.Sample(sclCh, i)
		curSDA := buf.Sample(sdaCh, i)

		tsNs := buf.TimestampNs(i)

		// Detect events based on transitions.
		var ev i2cEvent

		if curSCL == prevSCL {
			// SCL stable — check SDA transitions.
			if prevSCL == 1 {
				// SDA transition while SCL high.
				if prevSDA == 1 && curSDA == 0 {
					// START condition.
					ev = evStart
				} else if prevSDA == 0 && curSDA == 1 {
					// STOP condition.
					ev = evStop
				}
			}
		} else if curSCL == 1 && prevSCL == 0 {
			// SCL rising edge.
			ev = evSCLRise
		}

		switch ev {
		case evStart:
			// Repeated START: emit current transaction, start new.
			if tx != nil {
				emitFrame(tsNs)
			}
			tx = &transaction{
				startNs: tsNs,
			}
			state = stateAddress

		case evStop:
			// End of transaction.
			if tx != nil {
				emitFrame(tsNs)
			}
			state = stateIdle

		case evSCLRise:
			if state == stateIdle || tx == nil {
				// Nothing to decode.
			} else {
				// Sample SDA at this rising edge.
				bit := curSDA
				tx.bitCount++
				tx.accumBits = (tx.accumBits << 1) | uint16(bit)

				if state == stateAddress {
					if tx.bitCount == 8 {
						// 8 bits received: upper 7 bits = address, bit 0 = R/W.
						tx.address = uint8(tx.accumBits>>1) & 0x7F
						tx.isRead = (tx.accumBits & 1) == 1
					} else if tx.bitCount == 9 {
						// 9th bit is ACK from slave.
						ack := bit == 0 // 0 = ACK, 1 = NACK
						if !ack {
							// NACK on address — anomaly.
							fi := frameIndex
							result.Anomalies = append(result.Anomalies, schema.Anomaly{
								Severity:    "warning",
								Protocol:    "i2c",
								FrameIndex:  &fi,
								TimestampNs: tsNs,
								Type:        "nack_address",
								Message:     fmt.Sprintf("NACK received for address 0x%02X", tx.address),
								Context: map[string]any{
									"address": fmt.Sprintf("0x%02X", tx.address),
								},
							})
						}
						// Transition to data state.
						tx.bitCount = 0
						tx.accumBits = 0
						state = stateData
					}
				} else if state == stateData {
					if tx.bitCount == 8 {
						// 8 data bits accumulated, wait for ACK.
					} else if tx.bitCount == 9 {
						// 9th bit is ACK/NACK.
						dataByte := uint8(tx.accumBits >> 1)
						ack := bit == 0 // 0 = ACK, 1 = NACK
						tx.dataBytes = append(tx.dataBytes, dataByte)
						tx.ackBits = append(tx.ackBits, !ack)
						if !ack && !tx.isRead {
							// NACK during write data — anomaly.
							fi := frameIndex
							result.Anomalies = append(result.Anomalies, schema.Anomaly{
								Severity:    "warning",
								Protocol:    "i2c",
								FrameIndex:  &fi,
								TimestampNs: tsNs,
								Type:        "nack_data",
								Message:     fmt.Sprintf("NACK received for data byte 0x%02X", dataByte),
								Context: map[string]any{
									"data": fmt.Sprintf("0x%02X", dataByte),
								},
							})
						}
						tx.bitCount = 0
						tx.accumBits = 0
					}
				}
			}
		}

		prevSCL = curSCL
		prevSDA = curSDA
	}

	// If we reach the end of the buffer with an in-progress transaction, emit it.
	if tx != nil && (len(tx.dataBytes) > 0 || state == stateData) {
		emitFrame(buf.TimestampNs(buf.NumSamples - 1))
	}

	return result, nil
}

// DetectApplicability estimates how likely this buffer contains I2C data.
// It looks for two channels idling high with START conditions (SDA falls while SCL high).
func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf == nil || buf.NumSamples < 2 || buf.NumChannels < 2 {
		return 0
	}

	// For each pair of channels, check for I2C-like characteristics.
	bestScore := 0.0

	for sclCh := 0; sclCh < buf.NumChannels; sclCh++ {
		for sdaCh := 0; sdaCh < buf.NumChannels; sdaCh++ {
			if sclCh == sdaCh {
				continue
			}

			// Both channels should idle high.
			sclFirst := buf.Sample(sclCh, 0)
			sdaFirst := buf.Sample(sdaCh, 0)
			sclLast := buf.Sample(sclCh, buf.NumSamples-1)
			sdaLast := buf.Sample(sdaCh, buf.NumSamples-1)

			if sclFirst != 1 || sdaFirst != 1 || sclLast != 1 || sdaLast != 1 {
				continue
			}

			// Look for START conditions: SDA falls while SCL high.
			startCount := 0
			stopCount := 0
			prevSCL := buf.Sample(sclCh, 0)
			prevSDA := buf.Sample(sdaCh, 0)

			for i := uint64(1); i < buf.NumSamples; i++ {
				curSCL := buf.Sample(sclCh, i)
				curSDA := buf.Sample(sdaCh, i)

				if curSCL == prevSCL && prevSCL == 1 {
					if prevSDA == 1 && curSDA == 0 {
						startCount++
					} else if prevSDA == 0 && curSDA == 1 {
						stopCount++
					}
				}

				prevSCL = curSCL
				prevSDA = curSDA
			}

			if startCount > 0 && stopCount > 0 {
				score := 0.5
				if startCount >= 2 {
					score = 0.7
				}
				if score > bestScore {
					bestScore = score
				}
			}
		}
	}

	return bestScore
}
