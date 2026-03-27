package decoder

import (
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/schema"
)

// EdgeDirection indicates whether a signal transition is rising or falling.
type EdgeDirection int

const (
	Rising  EdgeDirection = iota
	Falling
)

// String returns a human-readable representation of the edge direction.
func (d EdgeDirection) String() string {
	if d == Rising {
		return "rising"
	}
	return "falling"
}

// Edge represents a single signal transition on a channel.
type Edge struct {
	SampleIndex uint64
	TimestampNs uint64
	Direction   EdgeDirection
}

// DetectEdges scans all samples in buf for the given channel and returns every
// transition (rising or falling edge) in order.
func DetectEdges(buf *hal.SampleBuffer, channel int) []Edge {
	if buf == nil || buf.NumSamples == 0 {
		return nil
	}

	var edges []Edge
	prev := buf.Sample(channel, 0)

	for i := uint64(1); i < buf.NumSamples; i++ {
		curr := buf.Sample(channel, i)
		if curr != prev {
			var dir EdgeDirection
			if curr == 1 {
				dir = Rising
			} else {
				dir = Falling
			}
			edges = append(edges, Edge{
				SampleIndex: i,
				TimestampNs: buf.TimestampNs(i),
				Direction:   dir,
			})
			prev = curr
		}
	}

	return edges
}

// AnalyzeChannels returns a ChannelStats entry for every channel in buf.
// For each channel it counts edges, estimates frequency from rising-edge
// intervals, and computes duty cycle as the fraction of high samples.
func AnalyzeChannels(buf *hal.SampleBuffer) []schema.ChannelStats {
	if buf == nil {
		return nil
	}

	stats := make([]schema.ChannelStats, buf.NumChannels)

	for ch := 0; ch < buf.NumChannels; ch++ {
		edges := DetectEdges(buf, ch)

		// Count high samples for duty cycle.
		var highCount uint64
		for i := uint64(0); i < buf.NumSamples; i++ {
			if buf.Sample(ch, i) == 1 {
				highCount++
			}
		}

		s := schema.ChannelStats{
			ID:        ch,
			EdgeCount: len(edges),
		}

		// Duty cycle: fraction of samples that are high.
		if buf.NumSamples > 0 {
			dc := float64(highCount) / float64(buf.NumSamples)
			s.DutyCycle = &dc
		}

		// Frequency estimation: use rising edge intervals.
		// freq = (risingCount - 1) * 1e9 / intervalNs
		var risingEdges []Edge
		for _, e := range edges {
			if e.Direction == Rising {
				risingEdges = append(risingEdges, e)
			}
		}

		if len(risingEdges) >= 2 && buf.SampleRate > 0 {
			first := risingEdges[0].SampleIndex
			last := risingEdges[len(risingEdges)-1].SampleIndex
			intervalSamples := last - first
			if intervalSamples > 0 {
				// Convert sample interval to nanoseconds.
				intervalNs := float64(intervalSamples) * 1e9 / float64(buf.SampleRate)
				freq := float64(len(risingEdges)-1) * 1e9 / intervalNs
				s.FrequencyHz = &freq
			}
		}

		stats[ch] = s
	}

	return stats
}
