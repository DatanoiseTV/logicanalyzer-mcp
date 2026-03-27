package uart

import (
	"fmt"
	"unicode"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// Decoder implements a native UART 8N1 decoder.
type Decoder struct{}

// New returns a new UART Decoder instance.
func New() *Decoder {
	return &Decoder{}
}

// ID returns the unique identifier for this decoder.
func (d *Decoder) ID() string {
	return "uart"
}

// Describe returns metadata about this decoder.
func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "uart",
		Name:        "UART",
		Description: "Universal Asynchronous Receiver/Transmitter (8N1) decoder",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "rx", Description: "Receive data line"},
		},
		OptionalChannels: []decoder.ChannelRole{
			{Name: "tx", Description: "Transmit data line"},
		},
		Options: []decoder.DecoderOption{
			{
				ID:          "baud_rate",
				Name:        "Baud Rate",
				Description: "UART baud rate in bits per second",
				Type:        "int",
				Default:     115200,
			},
			{
				ID:          "bit_order",
				Name:        "Bit Order",
				Description: "Bit order for data bits",
				Type:        "enum",
				Default:     "lsb",
				EnumValues:  []string{"lsb", "msb"},
			},
		},
		Tier: decoder.TierNative,
	}
}

// Decode decodes UART frames from the sample buffer using 8N1 framing.
func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	if buf == nil {
		return nil, fmt.Errorf("nil sample buffer")
	}

	// Get the RX channel.
	rxCh, ok := opts.Channels["rx"]
	if !ok {
		return nil, fmt.Errorf("required channel 'rx' not specified")
	}

	// Parse baud rate option (handle int, float64, uint64 variants).
	baudRate := 115200
	if v, exists := opts.Options["baud_rate"]; exists {
		switch bv := v.(type) {
		case int:
			baudRate = bv
		case float64:
			baudRate = int(bv)
		case uint64:
			baudRate = int(bv)
		case int64:
			baudRate = int(bv)
		}
	}

	// Parse bit order option.
	lsbFirst := true
	if v, exists := opts.Options["bit_order"]; exists {
		if s, ok := v.(string); ok && s == "msb" {
			lsbFirst = false
		}
	}

	if baudRate <= 0 {
		return nil, fmt.Errorf("invalid baud rate: %d", baudRate)
	}

	samplesPerBit := float64(buf.SampleRate) / float64(baudRate)
	if samplesPerBit < 1 {
		return nil, fmt.Errorf("sample rate %d too low for baud rate %d", buf.SampleRate, baudRate)
	}

	result := &decoder.DecodeResult{}
	frameIndex := 0

	// decodeFrame attempts to decode a UART frame starting at startEdge (the
	// first sample of the start bit). Returns (value, ok).
	decodeFrame := func(startEdge uint64) (byte, bool) {
		// Verify start bit at center.
		startCenter := uint64(float64(startEdge) + samplesPerBit/2)
		if startCenter >= buf.NumSamples || buf.Sample(rxCh, startCenter) != 0 {
			return 0, false
		}
		var value byte
		for bit := 0; bit < 8; bit++ {
			bitCenter := uint64(float64(startEdge) + samplesPerBit*float64(bit+1) + samplesPerBit/2)
			if bitCenter >= buf.NumSamples {
				return 0, false
			}
			b := buf.Sample(rxCh, bitCenter)
			if lsbFirst {
				value |= b << uint(bit)
			} else {
				value |= b << uint(7-bit)
			}
		}
		return value, true
	}

	// Scan the buffer for start bits.
	// We look for falling edges (high→low transition) and try to decode each
	// one as a UART start bit. After a successful frame decode we jump ahead
	// by exactly 10 bit-periods; consecutive bytes with no inter-byte gap are
	// handled by re-scanning from that position (which may itself be a
	// falling edge).
	pos := uint64(0)
	for pos < buf.NumSamples {
		// Find the next falling edge at or after pos.
		// Special case: if pos > 0 and buf.Sample(rxCh, pos-1)==1 and
		// buf.Sample(rxCh, pos)==0, then pos itself is already a falling edge.
		startEdge := uint64(0)
		found := false

		// Check if the current pos is already the start of a falling edge
		// (previous sample was high, current is low).
		if pos > 0 && buf.Sample(rxCh, pos-1) == 1 && buf.Sample(rxCh, pos) == 0 {
			startEdge = pos
			found = true
		} else {
			// Scan forward for a falling edge.
			prev := buf.Sample(rxCh, pos)
			for i := pos + 1; i < buf.NumSamples; i++ {
				curr := buf.Sample(rxCh, i)
				if prev == 1 && curr == 0 {
					startEdge = i
					found = true
					break
				}
				prev = curr
			}
		}

		if !found {
			break
		}

		value, ok := decodeFrame(startEdge)
		if !ok {
			// Not a valid start bit; skip past this edge and keep scanning.
			pos = startEdge + 1
			continue
		}

		// Check stop bit at center of the 10th bit period.
		stopCenter := uint64(float64(startEdge) + samplesPerBit*9 + samplesPerBit/2)
		frameStartNs := buf.TimestampNs(startEdge)
		frameEndSample := uint64(float64(startEdge) + samplesPerBit*10)
		if frameEndSample >= buf.NumSamples {
			frameEndSample = buf.NumSamples - 1
		}
		frameEndNs := buf.TimestampNs(frameEndSample)

		if stopCenter < buf.NumSamples && buf.Sample(rxCh, stopCenter) != 1 {
			// Framing error: stop bit is not high.
			fi := frameIndex
			result.Anomalies = append(result.Anomalies, schema.Anomaly{
				Severity:    "error",
				Protocol:    "uart",
				FrameIndex:  &fi,
				TimestampNs: frameStartNs,
				Type:        "framing_error",
				Message:     fmt.Sprintf("framing error at frame %d: stop bit not high", frameIndex),
				Context: map[string]any{
					"value": fmt.Sprintf("0x%02X", value),
				},
			})
		}

		// Build annotation string.
		hexStr := fmt.Sprintf("0x%02X", value)
		annotation := hexStr
		r := rune(value)
		if value >= 0x20 && value <= 0x7E && unicode.IsPrint(r) {
			annotation = fmt.Sprintf("%s '%c'", hexStr, r)
		}

		frame := schema.Frame{
			Index:      frameIndex,
			StartNs:    frameStartNs,
			EndNs:      frameEndNs,
			Data:       map[string]any{"value": hexStr},
			Annotation: annotation,
		}
		result.Frames = append(result.Frames, frame)
		frameIndex++

		// Advance past the full frame (start + 8 data + stop bits).
		// The next start bit (if back-to-back) begins exactly 10 bit-periods
		// after the current start edge.
		nextPos := uint64(float64(startEdge) + samplesPerBit*10)
		// Avoid infinite loops if arithmetic doesn't advance.
		if nextPos <= pos {
			nextPos = pos + 1
		}
		pos = nextPos
	}

	return result, nil
}

// DetectApplicability estimates how likely this buffer contains UART data.
// It checks each channel: idles high (first and last sample == 1), has falling edges.
// Returns 0.3–0.5 based on number of falling edges.
func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf == nil || buf.NumSamples < 2 {
		return 0
	}

	maxConfidence := 0.0

	for ch := 0; ch < buf.NumChannels; ch++ {
		first := buf.Sample(ch, 0)
		last := buf.Sample(ch, buf.NumSamples-1)

		// UART idles high.
		if first != 1 || last != 1 {
			continue
		}

		// Count falling edges.
		edges := decoder.DetectEdges(buf, ch)
		fallingCount := 0
		for _, e := range edges {
			if e.Direction == decoder.Falling {
				fallingCount++
			}
		}

		if fallingCount == 0 {
			continue
		}

		// Scale confidence: 0.3 for 1 falling edge, up to 0.5 for many.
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
