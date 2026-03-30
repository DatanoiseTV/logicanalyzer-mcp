package onewire

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// Decoder implements a native Dallas/Maxim 1-Wire protocol decoder.
type Decoder struct{}

// New returns a new 1-Wire Decoder instance.
func New() *Decoder {
	return &Decoder{}
}

// ID returns the unique identifier for this decoder.
func (d *Decoder) ID() string {
	return "1wire"
}

// Describe returns metadata about this decoder.
func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "1wire",
		Name:        "1-Wire",
		Description: "Dallas/Maxim 1-Wire protocol decoder (e.g., DS18B20)",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "dq", Description: "1-Wire data line (DQ)"},
		},
		Options: []decoder.DecoderOption{
			{
				ID:          "overdrive",
				Name:        "Overdrive Mode",
				Description: "Enable overdrive (high-speed) timing",
				Type:        "bool",
				Default:     false,
			},
		},
		Tier: decoder.TierNative,
	}
}

// Standard 1-Wire timing parameters (in microseconds).
const (
	stdResetLowMin = 480
	stdResetLowMax = 960
	stdPresenceMin = 60
	stdPresenceMax = 240
	stdSlotTotal   = 60  // minimum bit slot duration (us)
	stdReadSample  = 15  // sample point after falling edge (us)

	odResetLowMin = 48
	odResetLowMax = 96
	odPresenceMin = 8
	odPresenceMax = 24
	odSlotTotal   = 6
	odReadSample  = 2
)

// knownCommands maps 1-Wire command bytes to human-readable annotations.
var knownCommands = map[byte]string{
	0x33: "Read ROM",
	0xCC: "Skip ROM",
	0x44: "Convert T",
	0xBE: "Read Scratchpad",
	0x55: "Match ROM",
	0xF0: "Search ROM",
	0xEC: "Alarm Search",
}

// Decode decodes 1-Wire frames from the sample buffer.
func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	if buf == nil {
		return nil, fmt.Errorf("nil sample buffer")
	}

	dqCh, ok := opts.Channels["dq"]
	if !ok {
		return nil, fmt.Errorf("required channel 'dq' not specified")
	}

	overdrive := false
	if v, exists := opts.Options["overdrive"]; exists {
		if b, ok := v.(bool); ok {
			overdrive = b
		}
	}

	if buf.SampleRate == 0 {
		return nil, fmt.Errorf("sample rate is zero")
	}

	usToSamples := func(us int) uint64 {
		return uint64(float64(us) * float64(buf.SampleRate) / 1e6)
	}

	resetLowMinS := usToSamples(stdResetLowMin)
	resetLowMaxS := usToSamples(stdResetLowMax)
	presenceMinS := usToSamples(stdPresenceMin)
	presenceMaxS := usToSamples(stdPresenceMax)
	slotTotalS := usToSamples(stdSlotTotal)
	readSampleS := usToSamples(stdReadSample)

	if overdrive {
		resetLowMinS = usToSamples(odResetLowMin)
		resetLowMaxS = usToSamples(odResetLowMax)
		presenceMinS = usToSamples(odPresenceMin)
		presenceMaxS = usToSamples(odPresenceMax)
		slotTotalS = usToSamples(odSlotTotal)
		readSampleS = usToSamples(odReadSample)
	}

	result := &decoder.DecodeResult{}
	frameIndex := 0

	edges := decoder.DetectEdges(buf, dqCh)
	if len(edges) == 0 {
		return result, nil
	}

	// edgeIdx is our current position in the edge list.
	edgeIdx := 0

	// nextFallingFrom returns the index of the next falling edge at or after
	// edges[startEdgeIdx] with SampleIndex > minSample.
	nextFallingFrom := func(startEdgeIdx int, minSample uint64) int {
		for j := startEdgeIdx; j < len(edges); j++ {
			if edges[j].Direction == decoder.Falling && edges[j].SampleIndex > minSample {
				return j
			}
		}
		return -1
	}

	// nextRisingAfter returns the index of the next rising edge after edges[startEdgeIdx].
	nextRisingAfter := func(startEdgeIdx int) int {
		for j := startEdgeIdx + 1; j < len(edges); j++ {
			if edges[j].Direction == decoder.Rising {
				return j
			}
		}
		return -1
	}

	for edgeIdx < len(edges) {
		// Look for a falling edge (reset candidate).
		if edges[edgeIdx].Direction != decoder.Falling {
			edgeIdx++
			continue
		}

		resetFallingIdx := edgeIdx
		resetFallingSample := edges[resetFallingIdx].SampleIndex

		// Find the next rising edge — end of the low pulse.
		resetRisingIdx := nextRisingAfter(resetFallingIdx)
		if resetRisingIdx < 0 {
			break
		}

		lowDuration := edges[resetRisingIdx].SampleIndex - resetFallingSample

		if lowDuration < resetLowMinS || lowDuration > resetLowMaxS {
			edgeIdx++
			continue
		}

		// Found a reset pulse.
		resetEndSample := edges[resetRisingIdx].SampleIndex

		resetFrame := schema.Frame{
			Index:      frameIndex,
			StartNs:    edges[resetFallingIdx].TimestampNs,
			EndNs:      edges[resetRisingIdx].TimestampNs,
			Data:       map[string]any{"type": "reset"},
			Annotation: "Reset",
		}
		result.Frames = append(result.Frames, resetFrame)
		frameIndex++

		// Look for a presence pulse: next falling edge after reset rising,
		// within a short window, followed by a rising edge within presenceMax.
		presenceStartIdx := nextFallingFrom(resetRisingIdx+1, resetEndSample)
		presenceFound := false
		presenceEndSample := resetEndSample

		if presenceStartIdx >= 0 {
			gapSamples := edges[presenceStartIdx].SampleIndex - resetEndSample
			maxGap := usToSamples(70)
			if overdrive {
				maxGap = usToSamples(15)
			}

			if gapSamples <= maxGap {
				presenceRisingIdx := nextRisingAfter(presenceStartIdx)
				if presenceRisingIdx >= 0 {
					presenceDur := edges[presenceRisingIdx].SampleIndex - edges[presenceStartIdx].SampleIndex
					if presenceDur >= presenceMinS && presenceDur <= presenceMaxS {
						presenceFound = true
						presenceEndSample = edges[presenceRisingIdx].SampleIndex

						presenceFrame := schema.Frame{
							Index:      frameIndex,
							StartNs:    edges[presenceStartIdx].TimestampNs,
							EndNs:      edges[presenceRisingIdx].TimestampNs,
							Data:       map[string]any{"type": "presence"},
							Annotation: "Presence",
						}
						result.Frames = append(result.Frames, presenceFrame)
						frameIndex++

						edgeIdx = presenceRisingIdx + 1
					}
				}
			}
		}

		if !presenceFound {
			fi := frameIndex - 1
			result.Anomalies = append(result.Anomalies, schema.Anomaly{
				Severity:    "warning",
				Protocol:    "1wire",
				FrameIndex:  &fi,
				TimestampNs: buf.TimestampNs(resetEndSample),
				Type:        "no_presence_pulse",
				Message:     "no presence pulse detected after reset",
			})
			edgeIdx = resetRisingIdx + 1
			continue
		}

		// Decode bytes after the presence pulse.
		// Each bit slot begins with a falling edge from the master.
		// We sample at readSampleS after the falling edge.
		// A bit slot's falling edge is "short" (< resetLowMinS) compared to a reset.
		byteMinSample := presenceEndSample

		for {
			// Find next falling edge for a bit slot.
			bitFallingIdx := nextFallingFrom(edgeIdx, byteMinSample)
			if bitFallingIdx < 0 {
				break
			}

			// Peek: is this a reset (long low)?
			bitRisingIdx := nextRisingAfter(bitFallingIdx)
			if bitRisingIdx < 0 {
				break
			}
			slotLow := edges[bitRisingIdx].SampleIndex - edges[bitFallingIdx].SampleIndex
			if slotLow >= resetLowMinS {
				// New reset — break out of byte loop and let outer loop handle it.
				edgeIdx = bitFallingIdx
				break
			}

			// Decode 8 bits starting from this falling edge.
			byteVal := byte(0)
			byteStartSample := edges[bitFallingIdx].SampleIndex
			byteEndSample := byteStartSample
			validByte := true
			currentBitFallingIdx := bitFallingIdx

			for bit := 0; bit < 8; bit++ {
				if bit > 0 {
					// Find the next falling edge for this bit slot.
					currentBitFallingIdx = nextFallingFrom(currentBitFallingIdx+1, byteEndSample)
					if currentBitFallingIdx < 0 {
						validByte = false
						break
					}
					// Check it's not a reset.
					nextR := nextRisingAfter(currentBitFallingIdx)
					if nextR < 0 {
						validByte = false
						break
					}
					lowDur := edges[nextR].SampleIndex - edges[currentBitFallingIdx].SampleIndex
					if lowDur >= resetLowMinS {
						// Next reset — let outer loop handle.
						edgeIdx = currentBitFallingIdx
						validByte = false
						break
					}
				}

				fallingEdgeSample := edges[currentBitFallingIdx].SampleIndex
				sampleIdx := fallingEdgeSample + readSampleS
				if sampleIdx >= buf.NumSamples {
					validByte = false
					break
				}

				bitVal := buf.Sample(dqCh, sampleIdx)
				if bitVal == 1 {
					byteVal |= 1 << uint(bit)
				}

				// Advance byteEndSample to after this slot.
				byteEndSample = fallingEdgeSample + slotTotalS
			}

			if !validByte {
				break
			}

			annotation := knownCommands[byteVal]
			if annotation == "" {
				annotation = fmt.Sprintf("0x%02X", byteVal)
			} else {
				annotation = fmt.Sprintf("0x%02X (%s)", byteVal, annotation)
			}

			byteFrame := schema.Frame{
				Index:   frameIndex,
				StartNs: buf.TimestampNs(byteStartSample),
				EndNs:   buf.TimestampNs(byteEndSample),
				Data: map[string]any{
					"type":  "byte",
					"value": fmt.Sprintf("0x%02X", byteVal),
				},
				Annotation: annotation,
			}
			result.Frames = append(result.Frames, byteFrame)
			frameIndex++

			// Advance past this byte.
			byteMinSample = byteEndSample
			edgeIdx = currentBitFallingIdx + 1
		}
	}

	return result, nil
}

// DetectApplicability estimates how likely this buffer contains 1-Wire data.
func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf == nil || buf.NumSamples < 2 || buf.SampleRate == 0 {
		return 0
	}

	maxConfidence := 0.0

	for ch := 0; ch < buf.NumChannels; ch++ {
		first := buf.Sample(ch, 0)
		last := buf.Sample(ch, buf.NumSamples-1)
		if first != 1 || last != 1 {
			continue
		}

		edges := decoder.DetectEdges(buf, ch)
		if len(edges) < 2 {
			continue
		}

		minResetSamples := uint64(float64(stdResetLowMin) * float64(buf.SampleRate) / 1e6)

		foundReset := false
		for j := 0; j < len(edges)-1; j++ {
			if edges[j].Direction == decoder.Falling && edges[j+1].Direction == decoder.Rising {
				lowDur := edges[j+1].SampleIndex - edges[j].SampleIndex
				if lowDur >= minResetSamples {
					foundReset = true
					break
				}
			}
		}

		if foundReset {
			confidence := 0.6
			if confidence > maxConfidence {
				maxConfidence = confidence
			}
		}
	}

	return maxConfidence
}
