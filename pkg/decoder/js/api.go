package js

import (
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal"
)

// StreamAPI wraps a SampleBuffer and channel name→index mapping, exposing
// helper methods that are surfaced to JavaScript via goja's automatic Go
// method export.
type StreamAPI struct {
	buf      *hal.SampleBuffer
	channels map[string]int
}

// newStreamAPI constructs a StreamAPI for use in a JS VM.
func newStreamAPI(buf *hal.SampleBuffer, channels map[string]int) *StreamAPI {
	return &StreamAPI{buf: buf, channels: channels}
}

// channelIndex resolves a channel name to its integer index. If the name is
// not in the mapping it falls back to 0 so JS decoders stay runnable even
// with incomplete options.
func (s *StreamAPI) channelIndex(name string) int {
	if ch, ok := s.channels[name]; ok {
		return ch
	}
	return 0
}

// Sample returns the logic level (0 or 1) of the named channel at sampleIndex.
// Exposed to JS as stream.sample(channel, sampleIndex).
func (s *StreamAPI) Sample(channel string, sampleIndex int64) byte {
	ch := s.channelIndex(channel)
	return s.buf.Sample(ch, uint64(sampleIndex))
}

// NumSamples returns the total number of samples in the buffer.
// Exposed to JS as stream.numSamples.
func (s *StreamAPI) NumSamples() uint64 {
	return s.buf.NumSamples
}

// SampleRate returns the sample rate in Hz.
// Exposed to JS as stream.sampleRate.
func (s *StreamAPI) SampleRate() uint64 {
	return s.buf.SampleRate
}

// EdgeInfo is the shape returned by risingEdges / fallingEdges to JS.
type EdgeInfo struct {
	Timestamp   uint64 `json:"timestamp"`
	SampleIndex uint64 `json:"sampleIndex"`
}

// RisingEdges returns all rising-edge events on the named channel.
// Exposed to JS as stream.risingEdges(channel).
func (s *StreamAPI) RisingEdges(channel string) []EdgeInfo {
	ch := s.channelIndex(channel)
	edges := decoder.DetectEdges(s.buf, ch)
	var out []EdgeInfo
	for _, e := range edges {
		if e.Direction == decoder.Rising {
			out = append(out, EdgeInfo{
				Timestamp:   e.TimestampNs,
				SampleIndex: e.SampleIndex,
			})
		}
	}
	return out
}

// FallingEdges returns all falling-edge events on the named channel.
// Exposed to JS as stream.fallingEdges(channel).
func (s *StreamAPI) FallingEdges(channel string) []EdgeInfo {
	ch := s.channelIndex(channel)
	edges := decoder.DetectEdges(s.buf, ch)
	var out []EdgeInfo
	for _, e := range edges {
		if e.Direction == decoder.Falling {
			out = append(out, EdgeInfo{
				Timestamp:   e.TimestampNs,
				SampleIndex: e.SampleIndex,
			})
		}
	}
	return out
}

// ClockPeriod estimates the average clock period in nanoseconds for the named
// channel by computing the mean interval between consecutive rising edges.
// Returns 0 if there are fewer than 2 rising edges.
// Exposed to JS as stream.clockPeriod(channel).
func (s *StreamAPI) ClockPeriod(channel string) float64 {
	rising := s.RisingEdges(channel)
	if len(rising) < 2 {
		return 0
	}
	first := rising[0].Timestamp
	last := rising[len(rising)-1].Timestamp
	if last <= first {
		return 0
	}
	return float64(last-first) / float64(len(rising)-1)
}
