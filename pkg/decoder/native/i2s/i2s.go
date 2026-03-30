package i2s

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// Decoder implements a native I2S (Inter-IC Sound) decoder.
type Decoder struct{}

// New returns a new I2S Decoder instance.
func New() *Decoder {
	return &Decoder{}
}

// ID returns the unique identifier for this decoder.
func (d *Decoder) ID() string {
	return "i2s"
}

// Describe returns metadata about this decoder.
func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "i2s",
		Name:        "I2S",
		Description: "Inter-IC Sound (I2S) audio bus decoder",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "sck", Description: "Bit clock (BCLK)"},
			{Name: "ws", Description: "Word select / LR clock (LRCK)"},
			{Name: "sd", Description: "Serial data"},
		},
		Options: []decoder.DecoderOption{
			{
				ID:          "word_size",
				Name:        "Word Size",
				Description: "Number of bits per audio sample",
				Type:        "int",
				Default:     16,
			},
			{
				ID:          "format",
				Name:        "Format",
				Description: "I2S frame format",
				Type:        "enum",
				Default:     "standard",
				EnumValues:  []string{"standard", "left-justified", "right-justified"},
			},
		},
		Tier: decoder.TierNative,
	}
}

// toInt converts various numeric types to int.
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

// signExtend sign-extends a value of wordSize bits to a full int64.
func signExtend(value uint64, wordSize int) int64 {
	if wordSize <= 0 || wordSize >= 64 {
		return int64(value)
	}
	signBit := uint64(1) << uint(wordSize-1)
	if value&signBit != 0 {
		// Negative: extend the sign
		mask := ^((signBit << 1) - 1)
		return int64(value | mask)
	}
	return int64(value)
}

// Decode decodes I2S audio frames from the sample buffer.
//
// Standard I2S (Philips): WS transitions one SCK cycle before the MSB of the
// new channel. Data is sampled on the rising edge of SCK. MSB first.
func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	if buf == nil {
		return nil, fmt.Errorf("nil sample buffer")
	}

	// Required channels.
	sckCh, ok := opts.Channels["sck"]
	if !ok {
		return nil, fmt.Errorf("required channel 'sck' not specified")
	}
	wsCh, ok := opts.Channels["ws"]
	if !ok {
		return nil, fmt.Errorf("required channel 'ws' not specified")
	}
	sdCh, ok := opts.Channels["sd"]
	if !ok {
		return nil, fmt.Errorf("required channel 'sd' not specified")
	}

	// Parse options.
	wordSize := 16
	format := "standard"

	if v, exists := opts.Options["word_size"]; exists {
		if n, ok := toInt(v); ok && n > 0 {
			wordSize = n
		}
	}
	if v, exists := opts.Options["format"]; exists {
		if s, ok := v.(string); ok {
			format = s
		}
	}

	// Detect all SCK rising edges (data sampling edges).
	sckEdges := decoder.DetectEdges(buf, sckCh)

	result := &decoder.DecodeResult{}
	frameIndex := 0

	// State machine variables.
	var (
		bitCount    int
		accumulator uint64
		wordStartNs uint64
		// currentWS is the WS value being accumulated.
		// WS=0 → left channel, WS=1 → right channel.
		currentWS   byte = 0xFF // sentinel: not yet initialized
		prevWS      byte = 0xFF
		collecting  bool // true after the first WS transition (ignore idle bits)
		// skipNext is used for standard I2S: skip one edge after WS transition.
		skipNext bool
	)

	for _, edge := range sckEdges {
		if edge.Direction != decoder.Rising {
			continue
		}

		ws := buf.Sample(wsCh, edge.SampleIndex)

		// First edge: initialize state but don't collect yet.
		if prevWS == 0xFF {
			prevWS = ws
			currentWS = ws
			wordStartNs = edge.TimestampNs
			continue
		}

		wsChanged := ws != prevWS

		if wsChanged {
			// WS transition detected at this rising edge.
			// Emit the completed word for the previous channel (if collecting).
			if collecting && bitCount > 0 {
				if bitCount != wordSize {
					fi := frameIndex
					result.Anomalies = append(result.Anomalies, schema.Anomaly{
						Severity:    "warning",
						Protocol:    "i2s",
						FrameIndex:  &fi,
						TimestampNs: edge.TimestampNs,
						Type:        "word_size_mismatch",
						Message:     fmt.Sprintf("expected %d bits, got %d bits for %s channel", wordSize, bitCount, wsToChannel(currentWS)),
						Context: map[string]any{
							"expected_bits": wordSize,
							"actual_bits":   bitCount,
							"channel":       wsToChannel(currentWS),
						},
					})
				}
				emitFrame(result, &frameIndex, accumulator, bitCount, wordSize, currentWS, wordStartNs, edge.TimestampNs)
			}

			// Start collecting from this WS transition onward.
			collecting = true
			currentWS = ws
			prevWS = ws
			accumulator = 0
			bitCount = 0

			if format == "standard" {
				skipNext = true
				wordStartNs = edge.TimestampNs
				continue
			}
			wordStartNs = edge.TimestampNs
			// Left-justified: fall through to accumulate.
		} else {
			prevWS = ws
		}

		// Don't accumulate bits before the first WS transition.
		if !collecting {
			continue
		}

		// Skip one edge after WS transition for standard I2S.
		if skipNext {
			skipNext = false
			wordStartNs = edge.TimestampNs
		}

		// Accumulate bit (MSB first).
		sdBit := buf.Sample(sdCh, edge.SampleIndex)
		accumulator = (accumulator << 1) | uint64(sdBit)
		bitCount++

		// When we have a full word, emit the frame immediately.
		if bitCount == wordSize {
			emitFrame(result, &frameIndex, accumulator, bitCount, wordSize, currentWS, wordStartNs, edge.TimestampNs)
			accumulator = 0
			bitCount = 0
		}
	}

	// If there are leftover bits at end of buffer, check for anomaly.
	if bitCount > 0 {
		fi := frameIndex
		result.Anomalies = append(result.Anomalies, schema.Anomaly{
			Severity:    "warning",
			Protocol:    "i2s",
			FrameIndex:  &fi,
			TimestampNs: buf.TimestampNs(buf.NumSamples - 1),
			Type:        "incomplete_word",
			Message:     fmt.Sprintf("end of buffer reached with %d bits of an incomplete %s word", bitCount, wsToChannel(currentWS)),
			Context: map[string]any{
				"bits_received": bitCount,
				"channel":       wsToChannel(currentWS),
			},
		})
	}

	return result, nil
}

// wsToChannel converts a WS signal value to a channel name string.
// Standard I2S: WS=0 → left channel, WS=1 → right channel.
func wsToChannel(ws byte) string {
	if ws == 0 {
		return "left"
	}
	return "right"
}

// emitFrame appends a decoded audio frame to the result.
func emitFrame(result *decoder.DecodeResult, frameIndex *int, accumulator uint64, bitCount, wordSize int, ws byte, startNs, endNs uint64) {
	// If we received fewer bits than wordSize, shift to align MSB.
	if bitCount < wordSize && bitCount > 0 {
		accumulator <<= uint(wordSize - bitCount)
	}

	// Mask to wordSize bits.
	var mask uint64
	if wordSize >= 64 {
		mask = ^uint64(0)
	} else {
		mask = (uint64(1) << uint(wordSize)) - 1
	}
	value := accumulator & mask

	// Sign extend for audio samples.
	signed := signExtend(value, wordSize)

	channel := wsToChannel(ws)

	// Build hex string with appropriate width.
	hexDigits := (wordSize + 3) / 4
	hexFmt := fmt.Sprintf("0x%%0%dX", hexDigits)
	hexStr := fmt.Sprintf(hexFmt, value)

	channelLetter := "L"
	if channel == "right" {
		channelLetter = "R"
	}

	frame := schema.Frame{
		Index:   *frameIndex,
		StartNs: startNs,
		EndNs:   endNs,
		Data: map[string]any{
			"channel": channel,
			"value":   signed,
			"hex":     hexStr,
		},
		Annotation: fmt.Sprintf("%s: %d", channelLetter, signed),
	}
	result.Frames = append(result.Frames, frame)
	(*frameIndex)++
}

// DetectApplicability estimates how likely this buffer contains I2S data.
// It looks for a regular fast clock (SCK), a slower periodic signal (WS
// at SCK_freq / (2 * word_size)), and a data line.
func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf == nil || buf.NumSamples < 4 || buf.NumChannels < 3 {
		return 0
	}

	clockConfidence := 0.0
	wsConfidence := 0.0

	var clockEdgeCount int
	var clockFreq float64

	for ch := 0; ch < buf.NumChannels; ch++ {
		edges := decoder.DetectEdges(buf, ch)
		if len(edges) < 4 {
			continue
		}

		// Collect intervals between consecutive edges.
		intervals := make([]uint64, 0, len(edges)-1)
		for i := 1; i < len(edges); i++ {
			intervals = append(intervals, edges[i].SampleIndex-edges[i-1].SampleIndex)
		}

		// Compute mean and coefficient of variation.
		var sum uint64
		for _, iv := range intervals {
			sum += iv
		}
		mean := float64(sum) / float64(len(intervals))
		var varSum float64
		for _, iv := range intervals {
			diff := float64(iv) - mean
			varSum += diff * diff
		}
		variance := varSum / float64(len(intervals))
		cv := 0.0
		if mean > 0 {
			cv = variance / (mean * mean)
		}

		isRegularClock := cv < 0.1 && len(edges) >= 8
		isSlowerSignal := cv < 0.1 && len(edges) >= 4 && len(edges) < 16

		if isRegularClock && len(edges) > clockEdgeCount {
			clockEdgeCount = len(edges)
			if buf.SampleRate > 0 && mean > 0 {
				clockFreq = float64(buf.SampleRate) / mean
			}
			clockConfidence = 0.3
		}

		if isSlowerSignal && clockFreq > 0 {
			// WS should be approximately clockFreq / (2 * wordSize).
			// For 16-bit: WS = SCK / 32. For 32-bit: WS = SCK / 64.
			chFreq := 0.0
			if buf.SampleRate > 0 && mean > 0 {
				chFreq = float64(buf.SampleRate) / mean
			}
			if chFreq > 0 && clockFreq > 0 {
				ratio := clockFreq / chFreq
				// Ratio should be 2*wordSize = 32, 48, or 64 for common word sizes.
				if ratio >= 28 && ratio <= 70 {
					wsConfidence = 0.3
				}
			}
		}
	}

	combined := clockConfidence + wsConfidence
	if combined > 0.6 {
		combined = 0.6
	}
	if combined < 0.3 && clockConfidence > 0 {
		combined = 0.3
	}
	return combined
}
