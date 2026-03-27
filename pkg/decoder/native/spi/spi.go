package spi

import (
	"fmt"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// Decoder implements a native SPI decoder.
type Decoder struct{}

// New returns a new SPI Decoder instance.
func New() *Decoder {
	return &Decoder{}
}

// ID returns the unique identifier for this decoder.
func (d *Decoder) ID() string {
	return "spi"
}

// Describe returns metadata about this decoder.
func (d *Decoder) Describe() decoder.DecoderInfo {
	return decoder.DecoderInfo{
		ID:          "spi",
		Name:        "SPI",
		Description: "Serial Peripheral Interface (SPI) decoder",
		RequiredChannels: []decoder.ChannelRole{
			{Name: "clk", Description: "Clock line"},
			{Name: "mosi", Description: "Master Out Slave In data line"},
			{Name: "cs", Description: "Chip Select (active low)"},
		},
		OptionalChannels: []decoder.ChannelRole{
			{Name: "miso", Description: "Master In Slave Out data line"},
		},
		Options: []decoder.DecoderOption{
			{
				ID:          "cpol",
				Name:        "Clock Polarity",
				Description: "Clock idle state: 0 = idle low, 1 = idle high",
				Type:        "int",
				Default:     0,
			},
			{
				ID:          "cpha",
				Name:        "Clock Phase",
				Description: "Clock phase: 0 = sample on leading edge, 1 = sample on trailing edge",
				Type:        "int",
				Default:     0,
			},
			{
				ID:          "bit_order",
				Name:        "Bit Order",
				Description: "Bit order for data bits",
				Type:        "enum",
				Default:     "msb",
				EnumValues:  []string{"msb", "lsb"},
			},
			{
				ID:          "word_size",
				Name:        "Word Size",
				Description: "Number of bits per word",
				Type:        "int",
				Default:     8,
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

// Decode decodes SPI frames from the sample buffer.
func (d *Decoder) Decode(buf *hal.SampleBuffer, opts decoder.DecoderOptions) (*decoder.DecodeResult, error) {
	if buf == nil {
		return nil, fmt.Errorf("nil sample buffer")
	}

	// Required channels.
	clkCh, ok := opts.Channels["clk"]
	if !ok {
		return nil, fmt.Errorf("required channel 'clk' not specified")
	}
	mosiCh, ok := opts.Channels["mosi"]
	if !ok {
		return nil, fmt.Errorf("required channel 'mosi' not specified")
	}
	csCh, ok := opts.Channels["cs"]
	if !ok {
		return nil, fmt.Errorf("required channel 'cs' not specified")
	}

	// Optional MISO channel.
	misoCh, hasMiso := opts.Channels["miso"]

	// Parse options.
	cpol := 0
	cpha := 0
	wordSize := 8
	msbFirst := true

	if v, exists := opts.Options["cpol"]; exists {
		if n, ok := toInt(v); ok {
			cpol = n
		}
	}
	if v, exists := opts.Options["cpha"]; exists {
		if n, ok := toInt(v); ok {
			cpha = n
		}
	}
	if v, exists := opts.Options["word_size"]; exists {
		if n, ok := toInt(v); ok && n > 0 {
			wordSize = n
		}
	}
	if v, exists := opts.Options["bit_order"]; exists {
		if s, ok := v.(string); ok && s == "lsb" {
			msbFirst = false
		}
	}

	// Determine the sampling edge direction.
	// Sample on rising if (cpol==0 && cpha==0) || (cpol==1 && cpha==1).
	// Sample on falling otherwise.
	var sampleEdge decoder.EdgeDirection
	if (cpol == 0 && cpha == 0) || (cpol == 1 && cpha == 1) {
		sampleEdge = decoder.Rising
	} else {
		sampleEdge = decoder.Falling
	}

	// Detect all clock edges.
	clkEdges := decoder.DetectEdges(buf, clkCh)

	result := &decoder.DecodeResult{}
	frameIndex := 0

	// Accumulate bits across CS-active windows.
	var (
		bitCount    int
		mosiWord    uint32
		misoWord    uint32
		wordStartNs uint64
	)

	// Helper: emit a complete word as a frame.
	emitFrame := func(endNs uint64) {
		if bitCount == 0 {
			return
		}
		var mosiVal uint8
		var misoVal uint8
		if msbFirst {
			// Bits were accumulated MSB first; shift right to align if wordSize < 32.
			shift := wordSize - bitCount
			mosiVal = uint8((mosiWord >> uint(shift)) & 0xFF)
			if hasMiso {
				misoVal = uint8((misoWord >> uint(shift)) & 0xFF)
			}
		} else {
			mosiVal = uint8(mosiWord & 0xFF)
			if hasMiso {
				misoVal = uint8(misoWord & 0xFF)
			}
		}
		data := map[string]any{
			"mosi": fmt.Sprintf("0x%02X", mosiVal),
		}
		if hasMiso {
			data["miso"] = fmt.Sprintf("0x%02X", misoVal)
		}
		frame := schema.Frame{
			Index:      frameIndex,
			StartNs:    wordStartNs,
			EndNs:      endNs,
			Data:       data,
			Annotation: fmt.Sprintf("0x%02X", mosiVal),
		}
		result.Frames = append(result.Frames, frame)
		frameIndex++
		bitCount = 0
		mosiWord = 0
		misoWord = 0
	}

	for _, edge := range clkEdges {
		// Only process the sampling edge.
		if edge.Direction != sampleEdge {
			continue
		}

		// Only process when CS is asserted (low).
		cs := buf.Sample(csCh, edge.SampleIndex)
		if cs != 0 {
			// CS is high — if we have partial bits, that's an anomaly.
			if bitCount > 0 {
				fi := frameIndex
				result.Anomalies = append(result.Anomalies, schema.Anomaly{
					Severity:    "warning",
					Protocol:    "spi",
					FrameIndex:  &fi,
					TimestampNs: edge.TimestampNs,
					Type:        "incomplete_byte",
					Message:     fmt.Sprintf("CS deasserted mid-word after %d bits", bitCount),
					Context: map[string]any{
						"bits_received": bitCount,
					},
				})
				bitCount = 0
				mosiWord = 0
				misoWord = 0
			}
			continue
		}

		// Record start of a new word.
		if bitCount == 0 {
			wordStartNs = edge.TimestampNs
		}

		// Sample MOSI and optionally MISO.
		mosiBit := buf.Sample(mosiCh, edge.SampleIndex)
		var misoBit byte
		if hasMiso {
			misoBit = buf.Sample(misoCh, edge.SampleIndex)
		}

		// Accumulate bit.
		if msbFirst {
			mosiWord = (mosiWord << 1) | uint32(mosiBit)
			if hasMiso {
				misoWord = (misoWord << 1) | uint32(misoBit)
			}
		} else {
			mosiWord |= uint32(mosiBit) << uint(bitCount)
			if hasMiso {
				misoWord |= uint32(misoBit) << uint(bitCount)
			}
		}
		bitCount++

		if bitCount == wordSize {
			emitFrame(edge.TimestampNs)
		}
	}

	// If CS is still low and we have partial bits at end of buffer, emit anomaly.
	if bitCount > 0 {
		fi := frameIndex
		result.Anomalies = append(result.Anomalies, schema.Anomaly{
			Severity:    "warning",
			Protocol:    "spi",
			FrameIndex:  &fi,
			TimestampNs: buf.TimestampNs(buf.NumSamples - 1),
			Type:        "incomplete_byte",
			Message:     fmt.Sprintf("end of buffer reached mid-word after %d bits", bitCount),
			Context: map[string]any{
				"bits_received": bitCount,
			},
		})
	}

	return result, nil
}

// DetectApplicability estimates how likely this buffer contains SPI data.
// It looks for a channel with regular clock edges (CLK) and another that
// is mostly high but goes low (CS active-low pattern).
func (d *Decoder) DetectApplicability(buf *hal.SampleBuffer) float64 {
	if buf == nil || buf.NumSamples < 2 || buf.NumChannels < 2 {
		return 0
	}

	// Look for a clock-like channel: many evenly-spaced edges.
	clockConfidence := 0.0
	csConfidence := 0.0

	for ch := 0; ch < buf.NumChannels; ch++ {
		edges := decoder.DetectEdges(buf, ch)
		if len(edges) < 4 {
			continue
		}

		// Check for clock-like regularity: alternating rising/falling edges.
		alternating := true
		for i := 1; i < len(edges); i++ {
			if edges[i].Direction == edges[i-1].Direction {
				alternating = false
				break
			}
		}

		if alternating && len(edges) >= 8 {
			// Estimate regularity by checking interval variance.
			var intervals []uint64
			for i := 1; i < len(edges); i++ {
				intervals = append(intervals, edges[i].SampleIndex-edges[i-1].SampleIndex)
			}
			// Compute mean.
			var sum uint64
			for _, iv := range intervals {
				sum += iv
			}
			mean := float64(sum) / float64(len(intervals))
			// Compute variance.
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
			// Low coefficient of variation means regular clock.
			if cv < 0.1 {
				clockConfidence = 0.4
			} else if cv < 0.5 {
				clockConfidence = 0.25
			}
		}

		// Check for CS-like pattern: mostly high, has a low pulse in the middle.
		var highCount uint64
		for i := uint64(0); i < buf.NumSamples; i++ {
			if buf.Sample(ch, i) == 1 {
				highCount++
			}
		}
		dutyCycle := float64(highCount) / float64(buf.NumSamples)
		// CS is mostly high (>50%) but not always high, and starts/ends high.
		first := buf.Sample(ch, 0)
		last := buf.Sample(ch, buf.NumSamples-1)
		if dutyCycle > 0.5 && dutyCycle < 1.0 && first == 1 && last == 1 {
			csConfidence = 0.25
		}
	}

	combined := clockConfidence + csConfidence
	if combined > 0.6 {
		combined = 0.6
	}
	return combined
}
