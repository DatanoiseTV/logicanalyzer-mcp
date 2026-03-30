package can

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// Decoder implements a native CAN 2.0A bus decoder (standard 11-bit ID).
type Decoder struct{}

// New returns a new CAN Decoder instance.
func New() *Decoder {
	return &Decoder{}
}

// ID returns the unique identifier for this decoder.
func (d *Decoder) ID() string {
	return "can"
}

// Describe returns metadata about this decoder.
func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "can",
		Name:        "CAN Bus",
		Description: "CAN 2.0A standard 11-bit ID bus decoder",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "rx", Description: "CAN RX / single data line (dominant=0, recessive=1)"},
		},
		Options: []decoder.DecoderOption{
			{
				ID:          "bitrate",
				Name:        "Bit Rate",
				Description: "CAN bus bit rate in bits per second",
				Type:        "int",
				Default:     500000,
			},
			{
				ID:          "sample_point",
				Name:        "Sample Point",
				Description: "Sample point within a bit period (0.0–1.0)",
				Type:        "float",
				Default:     0.75,
			},
		},
		Tier: decoder.TierNative,
	}
}

// toInt converts common numeric interface types to int.
func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case int32:
		return int(n), true
	}
	return 0, false
}

// toFloat converts common numeric interface types to float64.
func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	}
	return 0, false
}

// Decode decodes CAN 2.0A frames from the sample buffer.
//
// CAN frame structure (standard 11-bit ID):
//
//	SOF(1) | ID(11) | RTR(1) | IDE(1,dom) | r0(1) | DLC(4) | Data(0-8 bytes) | CRC(15) | CRC_DEL(1) | ACK(1) | ACK_DEL(1) | EOF(7)
//
// Bit stuffing: after 5 consecutive equal bits, an opposite stuff bit is inserted
// (not applied in CRC delimiter, ACK, EOF fields).
func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	if buf == nil {
		return nil, fmt.Errorf("nil sample buffer")
	}

	rxCh, ok := opts.Channels["rx"]
	if !ok {
		return nil, fmt.Errorf("required channel 'rx' not specified")
	}

	// Parse options.
	bitrate := 500000
	if v, exists := opts.Options["bitrate"]; exists {
		if n, ok := toInt(v); ok && n > 0 {
			bitrate = n
		}
	}
	samplePoint := 0.75
	if v, exists := opts.Options["sample_point"]; exists {
		if f, ok := toFloat(v); ok && f > 0 && f < 1 {
			samplePoint = f
		}
	}

	if bitrate <= 0 {
		return nil, fmt.Errorf("invalid bitrate: %d", bitrate)
	}

	samplesPerBit := float64(buf.SampleRate) / float64(bitrate)
	if samplesPerBit < 1 {
		return nil, fmt.Errorf("sample rate %d too low for bitrate %d", buf.SampleRate, bitrate)
	}

	result := &decoder.DecodeResult{}
	frameIndex := 0

	// scanFrame attempts to decode one CAN frame starting at startSample (the
	// first sample of SOF, which must be dominant/0).
	// Returns (endSample, decoded, ok).
	scanFrame := func(startSample uint64) (uint64, *schema.Frame, []schema.Anomaly, bool) {
		// Helper: sample a bit at position bitPos (0=SOF) using the sample point.
		sampleAt := func(bitPos int) (byte, uint64) {
			sampleIdx := uint64(float64(startSample) + (float64(bitPos)+samplePoint)*samplesPerBit)
			if sampleIdx >= buf.NumSamples {
				return 0xFF, sampleIdx // sentinel
			}
			return buf.Sample(rxCh, sampleIdx), sampleIdx
		}

		// Bit stream reader with stuffing removal.
		// bitPos tracks the raw bit position (including stuff bits).
		// We read bits on demand.
		rawBitPos := 0
		consecutiveSame := 0
		lastBit := byte(0) // SOF is dominant (0)
		var anomalies []schema.Anomaly

		// readBit returns the next data bit (after removing stuff bits).
		// Returns (bit, rawBitPos_after, ok).
		readBit := func() (byte, bool) {
			for {
				b, idx := sampleAt(rawBitPos)
				if idx >= buf.NumSamples {
					return 0, false
				}
				rawBitPos++

				// Check for stuff bit.
				if consecutiveSame == 5 {
					// This should be a stuff bit of opposite polarity.
					if b == lastBit {
						// Stuff error.
						anomalies = append(anomalies, schema.Anomaly{
							Severity:    "error",
							Protocol:    "can",
							TimestampNs: buf.TimestampNs(idx),
							Type:        "stuff_error",
							Message:     "CAN bit stuffing error: 6 consecutive same-value bits",
						})
					}
					// Consume the stuff bit regardless.
					consecutiveSame = 0
					lastBit = b
					// Continue to read the next actual data bit.
					continue
				}

				// Update consecutive count.
				if b == lastBit {
					consecutiveSame++
				} else {
					consecutiveSame = 1
				}
				lastBit = b
				return b, true
			}
		}

		// Initialise: SOF is bit 0, dominant (0), already "seen" as lastBit=0.
		// The first raw bit (SOF) is already accounted for implicitly by the
		// caller verifying it's dominant. We read it here to set up state.
		sofBit, sofIdx := sampleAt(0)
		if sofIdx >= buf.NumSamples || sofBit != 0 {
			return 0, nil, nil, false
		}
		rawBitPos = 1
		consecutiveSame = 1
		lastBit = 0

		// Read 11-bit ID.
		var canID uint32
		for i := 10; i >= 0; i-- {
			b, ok := readBit()
			if !ok {
				return 0, nil, nil, false
			}
			if b == 1 {
				canID |= 1 << uint(i)
			}
		}

		// RTR bit.
		rtrBit, ok2 := readBit()
		if !ok2 {
			return 0, nil, nil, false
		}

		// IDE bit (must be dominant=0 for standard frame).
		ideBit, ok2 := readBit()
		if !ok2 {
			return 0, nil, nil, false
		}
		if ideBit != 0 {
			// Extended frame — not supported, skip.
			return 0, nil, nil, false
		}

		// r0 (reserved) bit.
		_, ok2 = readBit()
		if !ok2 {
			return 0, nil, nil, false
		}

		// DLC (4 bits).
		var dlc byte
		for i := 3; i >= 0; i-- {
			b, ok := readBit()
			if !ok {
				return 0, nil, nil, false
			}
			if b == 1 {
				dlc |= 1 << uint(i)
			}
		}
		if dlc > 8 {
			dlc = 8
		}

		// Data bytes.
		dataBytes := make([]byte, dlc)
		for byteIdx := range dataBytes {
			var byteVal byte
			for bit := 7; bit >= 0; bit-- {
				b, ok := readBit()
				if !ok {
					return 0, nil, nil, false
				}
				if b == 1 {
					byteVal |= 1 << uint(bit)
				}
			}
			dataBytes[byteIdx] = byteVal
		}

		// CRC (15 bits) — compute expected CRC over SOF+ID+RTR+IDE+r0+DLC+Data.
		// For now, read the transmitted CRC and check against computed value.
		var txCRC uint16
		for i := 14; i >= 0; i-- {
			b, ok := readBit()
			if !ok {
				return 0, nil, nil, false
			}
			if b == 1 {
				txCRC |= 1 << uint(i)
			}
		}

		// After CRC the stuff rules stop. Read fixed fields without destuffing.
		// CRC delimiter: must be recessive (1).
		crcDelIdx := uint64(float64(startSample) + (float64(rawBitPos)+samplePoint)*samplesPerBit)
		_ = crcDelIdx
		rawBitPos++ // CRC delimiter (not destuffed)

		// Compute expected CRC and check.
		computedCRC := computeCANCRC(canID, rtrBit, dlc, dataBytes)
		if txCRC != computedCRC {
			fi := frameIndex
			anomalies = append(anomalies, schema.Anomaly{
				Severity:    "error",
				Protocol:    "can",
				FrameIndex:  &fi,
				TimestampNs: buf.TimestampNs(startSample),
				Type:        "crc_error",
				Message:     fmt.Sprintf("CAN CRC error: got 0x%04X, expected 0x%04X", txCRC, computedCRC),
				Context: map[string]any{
					"id":           fmt.Sprintf("0x%03X", canID),
					"transmitted":  fmt.Sprintf("0x%04X", txCRC),
					"computed":     fmt.Sprintf("0x%04X", computedCRC),
				},
			})
		}

		// ACK slot (1) + ACK delimiter (1) + EOF (7 recessive bits).
		rawBitPos += 2 // ACK slot + ACK delimiter
		eofStart := rawBitPos
		eofOk := true
		for i := 0; i < 7; i++ {
			eofBit, eofIdx := sampleAt(eofStart + i)
			if eofIdx >= buf.NumSamples {
				eofOk = false
				break
			}
			if eofBit != 1 {
				fi := frameIndex
				anomalies = append(anomalies, schema.Anomaly{
					Severity:    "error",
					Protocol:    "can",
					FrameIndex:  &fi,
					TimestampNs: buf.TimestampNs(eofIdx),
					Type:        "form_error",
					Message:     fmt.Sprintf("CAN form error: EOF bit %d not recessive", i),
				})
				eofOk = false
				break
			}
		}
		_ = eofOk

		endBitPos := eofStart + 7
		endSample := uint64(float64(startSample) + float64(endBitPos)*samplesPerBit)
		if endSample >= buf.NumSamples {
			endSample = buf.NumSamples - 1
		}

		// Build data fields.
		dataHex := make([]string, len(dataBytes))
		for i, b := range dataBytes {
			dataHex[i] = fmt.Sprintf("0x%02X", b)
		}
		frameType := "data"
		if rtrBit == 1 {
			frameType = "remote"
		}

		frame := schema.Frame{
			Index:   frameIndex,
			StartNs: buf.TimestampNs(startSample),
			EndNs:   buf.TimestampNs(endSample),
			Data: map[string]any{
				"id":   fmt.Sprintf("0x%03X", canID),
				"dlc":  int(dlc),
				"data": dataHex,
				"type": frameType,
			},
			Annotation: fmt.Sprintf("ID:0x%03X DLC:%d %s", canID, dlc, frameType),
		}

		return endSample, &frame, anomalies, true
	}

	// Scan the buffer for CAN SOF bits (dominant after idle/IFS).
	// IFS = 3 recessive bits. Look for falling edges as SOF candidates.
	edges := decoder.DetectEdges(buf, rxCh)

	// lastFrameEnd tracks the sample index after which we should look for
	// the next SOF. Initialized to 0 so we start from the beginning.
	lastFrameEnd := uint64(0)

	for _, edge := range edges {
		if edge.Direction != decoder.Falling {
			continue
		}
		if edge.SampleIndex >= buf.NumSamples {
			break
		}
		// Skip edges that are inside a previously decoded frame.
		if edge.SampleIndex < lastFrameEnd {
			continue
		}

		endSample, frame, anomalies, ok := scanFrame(edge.SampleIndex)
		if !ok {
			continue
		}

		frame.Index = frameIndex
		result.Frames = append(result.Frames, *frame)
		frameIndex++
		for _, a := range anomalies {
			result.Anomalies = append(result.Anomalies, a)
		}

		// Advance past this frame so we don't re-decode it.
		lastFrameEnd = endSample + 1
	}

	return result, nil
}

// computeCANCRC computes the 15-bit CAN CRC over the bit stream:
// SOF(1,dom) + ID(11) + RTR(1) + IDE(1,dom) + r0(1,dom) + DLC(4) + Data bytes.
func computeCANCRC(id uint32, rtr byte, dlc byte, data []byte) uint16 {
	const poly = uint16(0x4599)
	crc := uint16(0)

	feedBit := func(b byte) {
		bit := uint16(b) & 1
		if ((crc >> 14) & 1) ^ bit != 0 {
			crc = ((crc << 1) & 0x7FFF) ^ poly
		} else {
			crc = (crc << 1) & 0x7FFF
		}
	}

	// SOF: dominant (0).
	feedBit(0)
	// 11-bit ID, MSB first.
	for i := 10; i >= 0; i-- {
		feedBit(byte((id >> uint(i)) & 1))
	}
	// RTR.
	feedBit(rtr)
	// IDE: dominant (0) for standard frame.
	feedBit(0)
	// r0: dominant (0).
	feedBit(0)
	// DLC (4 bits), MSB first.
	for i := 3; i >= 0; i-- {
		feedBit(byte((dlc >> uint(i)) & 1))
	}
	// Data bytes.
	for _, b := range data {
		for i := 7; i >= 0; i-- {
			feedBit(byte((b >> uint(i)) & 1))
		}
	}

	return crc
}

// DetectApplicability estimates how likely this buffer contains CAN bus data.
// Looks for dominant/recessive patterns consistent with CAN framing.
func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf == nil || buf.NumSamples < 2 {
		return 0
	}

	maxConfidence := 0.0

	for ch := 0; ch < buf.NumChannels; ch++ {
		// CAN idles recessive (1).
		first := buf.Sample(ch, 0)
		last := buf.Sample(ch, buf.NumSamples-1)
		if first != 1 || last != 1 {
			continue
		}

		edges := decoder.DetectEdges(buf, ch)
		if len(edges) < 4 {
			continue
		}

		// Count falling edges (dominant periods).
		fallingCount := 0
		for _, e := range edges {
			if e.Direction == decoder.Falling {
				fallingCount++
			}
		}
		if fallingCount == 0 {
			continue
		}

		// CAN has groups of dominant bits separated by recessive periods.
		// A basic heuristic: presence of falling edges with the bus idle high.
		confidence := 0.3
		if fallingCount >= 5 {
			confidence = 0.5
		} else if fallingCount >= 2 {
			confidence = 0.3 + float64(fallingCount-1)*0.05
		}
		if confidence > maxConfidence {
			maxConfidence = confidence
		}
	}

	return maxConfidence
}
